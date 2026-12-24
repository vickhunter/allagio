package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"affilio-api/internal/config"

	"github.com/gin-gonic/gin"
)

func writeBuiltPage(t *testing.T, dir, name, body string) {
	t.Helper()
	page := filepath.Join(dir, "landing-v9", name)
	if err := os.MkdirAll(page, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(page, "index.html"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mountBuiltLanding(t *testing.T, dir string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&HostedHandler{
		BaseURL:       "http://127.0.0.1:8080",
		AssetsPath:    dir,
		DownloadsPath: t.TempDir(),
	}).Mount(r)
	(&AgentEntry{AssetsPath: dir}).Mount(r)
	return r
}

func TestBuiltLandingPagesAndLLMsTxt(t *testing.T) {
	dir := t.TempDir()
	pages := map[string]string{
		"privacy": "<!doctype html><title>Privacy fixture</title>{{.BaseURL}}",
		"terms":   "<!doctype html><title>Terms fixture</title>{{.BaseURL}}",
		"agents":  "<!doctype html><title>Agents fixture</title>{{.BaseURL}}",
		"try":     "<!doctype html><title>Try fixture</title>{{.BaseURL}}",
		"live":    "<!doctype html><title>Live fixture</title>{{.BaseURL}}",
		"trade":   "<!doctype html><title>Trade fixture</title>{{.BaseURL}}",
		"start":   "<!doctype html><title>Start fixture</title>{{.BaseURL}}",
	}
	for name, body := range pages {
		writeBuiltPage(t, dir, name, body)
	}
	// Go serves /llms.txt and /llms-full.txt instead of the landing copies.
	// D-229 leaves those copies unsynced because ui/landing is frozen.
	for _, name := range []string{"llms.txt", "llms-full.txt"} {
		if err := os.WriteFile(filepath.Join(dir, "landing-v9", name), []byte("stale landing copy"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := mountBuiltLanding(t, dir)

	checks := []struct {
		path    string
		ctype   string
		body    string
		noindex bool
	}{
		{"/privacy", "text/html; charset=utf-8", pages["privacy"], false},
		{"/privacy/", "text/html; charset=utf-8", pages["privacy"], false},
		{"/terms", "text/html; charset=utf-8", pages["terms"], false},
		{"/terms/", "text/html; charset=utf-8", pages["terms"], false},
		{"/agents", "text/html; charset=utf-8", pages["agents"], false},
		{"/agents/", "text/html; charset=utf-8", pages["agents"], false},
		{"/try", "text/html; charset=utf-8", pages["try"], false},
		{"/try/", "text/html; charset=utf-8", pages["try"], false},
		{"/live", "text/html; charset=utf-8", pages["live"], false},
		{"/live/", "text/html; charset=utf-8", pages["live"], false},
		{"/trade", "text/html; charset=utf-8", pages["trade"], false},
		{"/trade/", "text/html; charset=utf-8", pages["trade"], false},
		{"/start", "text/html; charset=utf-8", pages["start"], false},
		{"/start/", "text/html; charset=utf-8", pages["start"], false},
	}
	for _, check := range checks {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, check.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", check.path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Type") != check.ctype {
			t.Fatalf("%s content-type %q", check.path, rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != check.body {
			t.Fatalf("%s body %q", check.path, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "404 page not found") {
			t.Fatalf("%s served the 404 page", check.path)
		}
		robots := rec.Header().Get("X-Robots-Tag")
		if check.noindex && robots != "noindex" {
			t.Fatalf("%s X-Robots-Tag %q", check.path, robots)
		}
		if !check.noindex && robots != "" {
			t.Fatalf("%s X-Robots-Tag %q", check.path, robots)
		}
	}

	assertDoc := func(path, contentType, want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Type") != contentType {
			t.Fatalf("%s content-type %q", path, rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != config.ExpandPublicBase(want, "") {
			t.Fatalf("%s returned the wrong document", path)
		}
		assertPublicDocHeaders(t, rec)
	}
	assertDoc("/llms.txt", "text/plain; charset=utf-8", llmsBody())
	assertDoc("/llms-full.txt", "text/plain; charset=utf-8", llmsFullDocument())

	const markdown = "text/markdown; charset=utf-8"
	assertDoc("/skill.md", markdown, skillMD)
	const mountedSkill = "# Hosted skill at {{PUBLIC_BASE_URL}}"
	if err := os.WriteFile(filepath.Join(dir, "landing-v9", "skill.md"), []byte(mountedSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	assertDoc("/skill.md", markdown, mountedSkill)

	missing := httptest.NewRecorder()
	r.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/no-such-page", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("unknown path: %d %s", missing.Code, missing.Body.String())
	}
	if !strings.Contains(missing.Body.String(), "That page is not on Allagio.") {
		t.Fatalf("unknown path body %q", missing.Body.String())
	}
}

func TestRepoLegalPagesAreFinalAndIndexable(t *testing.T) {
	const draftLine = "Draft. This text is not final and has not been approved yet."
	dir := "../../../affilio-wp/admin/build"
	for _, name := range []string{"privacy", "terms"} {
		if _, err := os.Stat(filepath.Join(dir, "landing-v9", name, "index.html")); err != nil {
			t.Fatalf("built %s page: %v", name, err)
		}
	}
	r := mountBuiltLanding(t, dir)
	for _, path := range []string{"/privacy", "/privacy/", "/terms", "/terms/", "/landing-v9/privacy/", "/landing-v9/terms/"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
		if strings.Contains(rec.Body.String(), draftLine) {
			t.Fatalf("%s body still shows the draft line", path)
		}
	}
	agentsBody, err := os.ReadFile(filepath.Join(dir, "landing-v9", "agents", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	var served string
	for _, path := range []string{"/agents", "/agents/", "/landing-v9/agents/"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("%s X-Robots-Tag %q", path, rec.Header().Get("X-Robots-Tag"))
		}
		if rec.Body.String() != string(agentsBody) {
			t.Fatalf("%s is not landing-v9/agents/index.html", path)
		}
		if served == "" {
			served = rec.Body.String()
		} else if rec.Body.String() != served {
			t.Fatalf("%s body differs from /agents", path)
		}
	}
}

func TestLegalPagesNoindexUntilApproved(t *testing.T) {
	if !LEGAL_PAGES_APPROVED {
		t.Fatal("LEGAL_PAGES_APPROVED defaults to true")
	}
	LEGAL_PAGES_APPROVED = false
	t.Cleanup(func() { LEGAL_PAGES_APPROVED = true })
	dir := t.TempDir()
	writeBuiltPage(t, dir, "privacy", "<!doctype html><title>Privacy</title>")
	writeBuiltPage(t, dir, "terms", "<!doctype html><title>Terms</title>")
	writeBuiltPage(t, dir, "agents", "<!doctype html><title>Agents</title>")
	r := mountBuiltLanding(t, dir)

	robots := func(path string, status int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != status {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Header().Get("X-Robots-Tag")
	}
	noindex := []string{
		"/privacy", "/privacy/", "/privacy//", "/terms", "/terms/", "/terms//",
		"/landing-v9/privacy/", "/landing-v9/terms/",
	}
	redirects := []string{
		"/landing-v9/privacy", "/landing-v9/privacy/index.html",
		"/landing-v9/terms", "/landing-v9/terms/index.html",
	}
	// Extra slashes and dot segments still resolve to the draft pages.
	dirty := []string{
		"/landing-v9//privacy/", "/landing-v9/privacy//", "/landing-v9/privacy/./",
		"/landing-v9//privacy/index.html", "/landing-v9/privacy/./index.html",
		"/landing-v9//terms/", "/landing-v9/terms//", "/landing-v9/terms/./",
		"/landing-v9//terms/index.html", "/landing-v9/terms/./index.html",
		"/landing-v9/../privacy/", "/landing-v9/../privacy/index.html", "/landing-v9/../privacy/index.html/.",
		"/landing-v9/../terms/", "/landing-v9/../terms/index.html", "/landing-v9/../terms/index.html/.",
	}
	for _, path := range noindex {
		if got := robots(path, http.StatusOK); got != "noindex" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}
	for _, path := range redirects {
		if got := robots(path, http.StatusMovedPermanently); got != "noindex" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}
	for _, path := range dirty {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK && rec.Code != http.StatusMovedPermanently {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if rec.Code == http.StatusOK && !strings.Contains(rec.Body.String(), "<title>") {
			t.Fatalf("%s did not serve the page: %s", path, rec.Body.String())
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "noindex" {
			t.Fatalf("%s %d X-Robots-Tag %q", path, rec.Code, got)
		}
	}
	draftMisses := []string{
		"/privacy/index.html", "/terms/index.html",
		"/docs/../privacy/index.html", "/docs/../terms/index.html",
	}
	for _, path := range draftMisses {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "noindex" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}
	agentsMiss := httptest.NewRecorder()
	r.ServeHTTP(agentsMiss, httptest.NewRequest(http.MethodGet, "/docs/../agents/index.html", nil))
	if agentsMiss.Code != http.StatusNotFound || agentsMiss.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("agents miss: %d %q", agentsMiss.Code, agentsMiss.Header().Get("X-Robots-Tag"))
	}
	for _, path := range []string{"/landing-v9/no-such", "/landing-v9/no-such/"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d location %s", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	for _, path := range []string{"/landing-v9//agents/", "/landing-v9/agents/./", "/landing-v9/agents/./index.html", "/landing-v9/../agents/index.html/."} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("X-Robots-Tag"); got != "" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}
	open := []string{"/agents", "/agents/", "/landing-v9/agents/"}
	for _, path := range open {
		if got := robots(path, http.StatusOK); got != "" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}
	openRedirects := []string{"/landing-v9/agents", "/landing-v9/agents/index.html"}
	for _, path := range openRedirects {
		if got := robots(path, http.StatusMovedPermanently); got != "" {
			t.Fatalf("%s X-Robots-Tag %q", path, got)
		}
	}

	LEGAL_PAGES_APPROVED = true
	for _, path := range append(noindex, open...) {
		if got := robots(path, http.StatusOK); got != "" {
			t.Fatalf("approved %s X-Robots-Tag %q", path, got)
		}
	}
	for _, path := range append(redirects, openRedirects...) {
		if got := robots(path, http.StatusMovedPermanently); got != "" {
			t.Fatalf("approved %s X-Robots-Tag %q", path, got)
		}
	}
	for _, path := range dirty {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("X-Robots-Tag"); got != "" {
			t.Fatalf("approved %s X-Robots-Tag %q", path, got)
		}
	}
	for _, path := range draftMisses {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound || rec.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("approved %s: %d %q", path, rec.Code, rec.Header().Get("X-Robots-Tag"))
		}
	}
}

func TestSlashRedirectWithoutHostedMount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/go/:code", func(c *gin.Context) {
		stampGoResponse(c)
		c.Status(http.StatusFound)
	})
	InstallSlashRedirect(r)

	slash := httptest.NewRecorder()
	r.ServeHTTP(slash, httptest.NewRequest(http.MethodGet, "/v1/go/abc/", nil))
	if slash.Code != http.StatusMovedPermanently || slash.Header().Get("Location") != "/v1/go/abc" {
		t.Fatalf("slash: %d %s", slash.Code, slash.Header().Get("Location"))
	}
	if slash.Header().Get("Cache-Control") != "no-store" || slash.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("headers cache %q robots %q", slash.Header().Get("Cache-Control"), slash.Header().Get("X-Robots-Tag"))
	}
	miss := httptest.NewRecorder()
	r.ServeHTTP(miss, httptest.NewRequest(http.MethodGet, "/landing-v9/no-such", nil))
	if miss.Code != http.StatusNotFound {
		t.Fatalf("miss: %d %s", miss.Code, miss.Header().Get("Location"))
	}
}

func TestBuiltLandingPagesMissingFilesStay404(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "landing-v9"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := mountBuiltLanding(t, dir)
	for _, path := range []string{"/privacy", "/terms", "/agents", "/no-such-page"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/docs/device-login.md") {
		t.Fatalf("generated llms: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("generated llms content-type %q", rec.Header().Get("Content-Type"))
	}
}
