package services

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type readinessRenderFunc func(context.Context, string) (string, error)

func (f readinessRenderFunc) Render(ctx context.Context, url string) (string, error) {
	return f(ctx, url)
}

const renderedCheckout = `<html><body><button>Buy now</button><a href="/privacy">Privacy</a><a href="/terms">Terms</a></body></html>`

func readinessSPAFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><div id="app"></div><script src="/bundle.js"></script></body></html>`)
	})
	mux.HandleFunc("/bundle.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, `document.getElementById('app').innerHTML = `+fmt.Sprintf("%q", renderedCheckout))
	})
	mux.HandleFunc("/checkout", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, renderedCheckout)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://127.0.0.1/checkout", http.StatusFound)
	})
	mux.HandleFunc("/pricing", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "Paid plan: $9/month")
	})
	mux.HandleFunc("/docs", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, longDocs())
	})
	mux.HandleFunc("/missing", http.NotFound)
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return server
}

func publicSPATestEngine(server *httptest.Server) *ReadinessEngine {
	return &ReadinessEngine{
		Client: server.Client(),
		LookupIPAddr: func(_ context.Context, host string) ([]net.IPAddr, error) {
			if host == "www.example.com" {
				return []net.IPAddr{{IP: net.ParseIP("192.168.1.8")}}, nil
			}
			return []net.IPAddr{{IP: net.ParseIP("203.0.113.1")}}, nil
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}
}

func TestReadinessSPAAndDeclaredCheckout(t *testing.T) {
	server := readinessSPAFixture(t)
	engine := publicSPATestEngine(server)
	origin := "https://example.com"
	product := ReadinessProduct{WebsiteURL: origin, PricingURL: origin + "/pricing", DocsURL: origin + "/docs"}
	engine.Renderer = readinessRenderFunc(func(ctx context.Context, raw string) (string, error) {
		if _, ok := ctx.Deadline(); !ok || strings.TrimSuffix(raw, "/") != origin {
			t.Fatalf("unexpected renderer input %q", raw)
		}
		return renderedCheckout, nil
	})
	if result := engine.Assess(context.Background(), product); result.Status != "ready" {
		t.Fatalf("rendered checkout and marker gates: %+v", result.Checks)
	}
	engine.Renderer = nil
	product.CheckoutURL = origin + "/checkout"
	if result := engine.Assess(context.Background(), product); result.Status != "ready" {
		t.Fatalf("declared checkout fallback: %+v", result.Checks)
	}
	for _, raw := range []string{"", "http://example.com/checkout", "file:///checkout", "https://unrelated.example/checkout", "https://192.168.1.10/checkout", "https://127.0.0.1/checkout", "https://www.example.com/checkout", origin + "/redirect", origin + "/missing"} {
		t.Run(raw, func(t *testing.T) {
			product.CheckoutURL = raw
			result := engine.Assess(context.Background(), product)
			check := findCheck(t, result.Checks, "checkout_present")
			if result.Status != "failing" || check.Status != "fail" || !strings.Contains(check.Remediation, "checkout_url") {
				t.Fatalf("invalid checkout was not rejected: %+v", result.Checks)
			}
		})
	}
	product.CheckoutURL = origin + "/checkout"
	engine.Renderer = readinessRenderFunc(func(ctx context.Context, _ string) (string, error) {
		limited, cancel := context.WithTimeout(ctx, time.Millisecond)
		defer cancel()
		<-limited.Done()
		return "", limited.Err()
	})
	if result := engine.Assess(context.Background(), product); result.Status != "ready" {
		t.Fatalf("renderer timeout did not fall back: %+v", result.Checks)
	}
	product.DocsURL = origin + "/missing"
	if result := engine.Assess(context.Background(), product); result.Status != "failing" || findCheck(t, result.Checks, "docs_present").Status != "fail" {
		t.Fatalf("checkout overrode a real docs failure: %+v", result.Checks)
	}
}
