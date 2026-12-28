package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLoginAcceptsPublicPageReturn(t *testing.T) {
	for _, raw := range []string{"/you", "/you/", "/publishers/setup", "/publishers/setup/", "/publishers/setup?source=cursor", "/you/?source=panel", "/owner/deals", "/owner/deals/deal_a-B_9", "/owner/permissions", "/owner/listing", "/owner/matches", "/owner/spaces", "/owner/spaces/new", "/owner/spaces/sp_a-B_9", "/owner/answer/req_a-B_9", "/owner/listing?as=maker"} {
		if _, ok := loginReturnPathAllowed(raw); !ok {
			t.Fatalf("refused same-origin return %s", raw)
		}
	}

	gin.SetMode(gin.TestMode)
	h := &HostedHandler{BaseURL: "http://127.0.0.1:8080"}
	r := gin.New()
	h.Mount(r)
	// These must be HTTP 400 from LoginStart. A looser allowlist (prefix match,
	// a dropped fragment check, or a dropped absolute-URL check) lets one through.
	refused := []string{
		"/publishers/setupx",
		"/you/evil",
		"/owner/deals/deal_a/../../evil",
		"/owner/deals/other",
		"/you#x",
		"//evil.com/you",
		"https://evil.com/you",
		"https://evil.com/you/",
		"/YOU",
		"/publishers",
		"/yo",
		"/you//",
		"/you/../admin",
		"/you x",
		"https:/you",
		" /you",
		"/you\t",
		"/Publishers/Setup",
	}
	for _, raw := range refused {
		if _, ok := loginReturnPathAllowed(raw); ok {
			t.Fatalf("allowed unsafe return %s", raw)
		}
		req := httptest.NewRequest(http.MethodGet, "/auth/login?return_to="+url.QueryEscape(raw), nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid return path") {
			t.Fatalf("%s: %d %s", raw, rec.Code, rec.Body.String())
		}
	}
	// The %23 form is /you#x after the query is decoded.
	encoded := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
	encoded.URL.RawQuery = "return_to=%2Fyou%23x"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, encoded)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid return path") {
		t.Fatalf("%%23 form: %d %s", rec.Code, rec.Body.String())
	}
	for _, raw := range []string{"https://evil.example", "//evil.example", "/you/%ZZ", "/%ZZ", `/you/\evil`} {
		if _, ok := loginReturnPathAllowed(raw); ok {
			t.Fatalf("allowed unsafe return %s", raw)
		}
	}
}

func TestLoginAcceptsDealPerformancePageReturn(t *testing.T) {
	h := &HostedHandler{BaseURL: "http://127.0.0.1:8080"}
	r := gin.New()
	h.Mount(r)
	const page = "/owner/deal-performance?from=2026-12-01&to=2026-12-15&group_by=category"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, page, nil))
	wantLoginURL := "/auth/login?return_to=" + url.QueryEscape(page)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != wantLoginURL {
		t.Fatalf("signed-out report: %d %q, want redirect to %q", rec.Code, rec.Header().Get("Location"), wantLoginURL)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, wantLoginURL, nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "sign-in is starting") {
		t.Fatalf("HTML report return path did not reach login: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := loginReturnPathAllowed("/owner/api/deal-performance"); ok {
		t.Fatal("API report must not be an allowed login return path")
	}
}

func TestPublicPagesIgnoreBadReturnTo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &HostedHandler{
		BaseURL:       "http://127.0.0.1:8080",
		AssetsPath:    filepath.Join(repoRoot(t), "affilio-wp", "admin", "build"),
		DownloadsPath: t.TempDir(),
	}
	r := gin.New()
	h.Mount(r)
	queries := []string{"return_to=%ZZ", "return_to=https://evil.example/x"}
	pages := []struct {
		path   string
		marker string
	}{
		{path: "/you", marker: "Approval rules"},
		{path: "/you/", marker: "Approval rules"},
		{path: "/publishers/setup", marker: "Set up WordPress"},
		{path: "/publishers/setup/", marker: "Set up WordPress"},
	}
	for _, page := range pages {
		for _, query := range queries {
			req := httptest.NewRequest(http.MethodGet, page.path, nil)
			req.URL.RawQuery = query
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s?%s: %d %s", page.path, query, rec.Code, rec.Body.String())
			}
			if loc := rec.Header().Get("Location"); loc != "" {
				t.Fatalf("%s?%s redirected to %s", page.path, query, loc)
			}
			if !strings.Contains(rec.Body.String(), page.marker) {
				t.Fatalf("%s?%s missing %q", page.path, query, page.marker)
			}
		}
	}
}
