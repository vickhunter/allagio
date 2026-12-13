package services

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// siteHomeEngine routes every public dial to one local TLS server, so the
// tests read "https://name/" for any name without a network.
func siteHomeEngine(t *testing.T, handler http.Handler, ip string) (*ReadinessEngine, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return &ReadinessEngine{
		Client: &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}},
		LookupIPAddr: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
		},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}, &hits
}

func TestFetchSiteHomeRefusesLoopback(t *testing.T) {
	e, hits := siteHomeEngine(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<h1>secret</h1>"))
	}), "127.0.0.1")
	for _, raw := range []string{"https://loopback-site.com/", "https://127.0.0.1/", "https://[::1]/"} {
		if body, ok := e.FetchSiteHome(context.Background(), raw, 1024); ok || body != "" {
			t.Fatalf("%s was read: %q", raw, body)
		}
	}
	if (&ReadinessEngine{}).hostAllowed(context.Background(), "https://localhost/") == nil {
		t.Fatal("the default engine allowed localhost")
	}
	if hits.Load() != 0 {
		t.Fatalf("loopback target was dialed %d times", hits.Load())
	}
}

func TestFetchSiteHomeRedirectsStayOnTheSite(t *testing.T) {
	var elsewhere atomic.Int32
	e, _ := siteHomeEngine(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "site-one.com":
			http.Redirect(w, r, "https://www.site-one.com/", http.StatusMovedPermanently)
		case "www.site-one.com":
			if r.Header.Get("User-Agent") != SiteHomeUserAgent || r.Header.Get("Cookie") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte("<h1>home</h1>"))
		case "jump-site.com":
			http.Redirect(w, r, "https://other-site.net/", http.StatusFound)
		case "plain-site.com":
			http.Redirect(w, r, "http://www.plain-site.com/", http.StatusFound)
		default:
			elsewhere.Add(1)
			_, _ = w.Write([]byte("<h1>elsewhere</h1>"))
		}
	}), "203.0.113.10")
	if body, ok := e.FetchSiteHome(context.Background(), "https://site-one.com/", 1024); !ok || body != "<h1>home</h1>" {
		t.Fatalf("www redirect: ok=%v body=%q", ok, body)
	}
	for _, raw := range []string{"https://jump-site.com/", "https://plain-site.com/", "http://site-one.com/", "https://site-one.com:8443/", "https://user@site-one.com/"} {
		if body, ok := e.FetchSiteHome(context.Background(), raw, 1024); ok || body != "" {
			t.Fatalf("%s was read: %q", raw, body)
		}
	}
	if elsewhere.Load() != 0 {
		t.Fatalf("another site was fetched %d times", elsewhere.Load())
	}
}

func TestFetchSiteHomeCapsTheBody(t *testing.T) {
	e, _ := siteHomeEngine(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", 1<<20)))
	}), "203.0.113.10")
	body, ok := e.FetchSiteHome(context.Background(), "https://big-site.com/", 256<<10)
	if !ok || len(body) != 256<<10 {
		t.Fatalf("ok=%v len=%d", ok, len(body))
	}
}

func TestSameSiteHost(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"site.com", "site.com", true},
		{"site.com", "www.site.com", true},
		{"www.site.com", "site.com", true},
		{"site.com", "blog.site.com", false},
		{"site.com", "site.com.evil.net", false},
		{"site.com", "wwwsite.com", false},
		{"site.com", "", false},
	} {
		if got := SameSiteHost(tc.a, tc.b); got != tc.want {
			t.Fatalf("%s -> %s = %v", tc.a, tc.b, got)
		}
	}
}
