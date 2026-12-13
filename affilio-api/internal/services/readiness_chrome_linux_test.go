package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestReadinessChromeFiltersResourceRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", r.URL.Query().Get("next"))
		w.WriteHeader(http.StatusFound)
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	probe := publicSPATestEngine(server)
	client := probe.httpClient()
	defer client.CloseIdleConnections()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	p := chromePipe{ctx: context.Background(), probe: probe, client: client}
	for _, next := range []string{"/bundle.js", "https://www.example.com/blocked", "http://10.0.0.1/blocked", "http://127.0.0.1/blocked", "http://169.254.169.254/blocked", "file:///blocked", "data:text/plain,blocked"} {
		_, ok := p.fetch("https://example.com/?next="+next, http.MethodGet, nil)
		if ok != (next == "/bundle.js") {
			t.Errorf("browser resource redirect %q allowed: %t", next, ok)
		}
	}
}

func TestReadinessLocalChrome(t *testing.T) {
	path := os.Getenv("ALLAGIO_READINESS_CHROME")
	if path == "" {
		t.Skip("no local Chromium binary configured")
	}
	server := readinessSPAFixture(t)
	probe := publicSPATestEngine(server)
	r := &readinessChrome{binary: path, probe: *probe}
	body, err := r.Render(context.Background(), "https://example.com/")
	if err != nil || !strings.Contains(body, "<button>Buy now</button>") {
		t.Fatalf("render checkout: %v", err)
	}
}
