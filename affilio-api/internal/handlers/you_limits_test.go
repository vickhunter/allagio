package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestYouLimitsSignedOut(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &HostedHandler{
		BaseURL:       "http://127.0.0.1:8080",
		AssetsPath:    filepath.Join(repoRoot(t), "affilio-wp", "admin", "build"),
		DownloadsPath: t.TempDir(),
	}
	r := gin.New()
	h.Mount(r)

	for _, path := range []string{"/you", "/you/"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assertYouLimitsPage(t, path+" signed out", rec, true)
	}
}

func TestYouLimitsSignedIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h := &HostedHandler{
		DB:            db,
		BaseURL:       "http://127.0.0.1:8080",
		AssetsPath:    filepath.Join(repoRoot(t), "affilio-wp", "admin", "build"),
		DownloadsPath: t.TempDir(),
	}
	r := gin.New()
	h.Mount(r)
	_, cookie := testOwnerSession(t, h, "you-limits-owner", "limits@example.com")
	for _, path := range []string{"/you", "/you/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assertYouLimitsPage(t, path+" signed in", rec, true)
	}
}

func TestYouLimitsMissingAssetIsPlainPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "home.html"), []byte("<!doctype html><title>Offer Rails</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &HostedHandler{BaseURL: "http://127.0.0.1:8080", AssetsPath: dir, DownloadsPath: t.TempDir()}
	r := gin.New()
	h.Mount(r)
	for _, path := range []string{"/you", "/you/"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assertYouLimitsPage(t, path+" missing file", rec, false)
	}
	sourced := httptest.NewRecorder()
	r.ServeHTTP(sourced, httptest.NewRequest(http.MethodGet, "/you/?source=panel", nil))
	assertYouLimitsPage(t, "missing file keeps source", sourced, false)
	for _, href := range []string{`href="/?source=panel"`, `href="/makers/?source=panel"`, `href="/publishers/?source=panel"`, `href="/protocol/?source=panel"`} {
		if !strings.Contains(sourced.Body.String(), href) {
			t.Fatalf("plain page dropped %s\n%s", href, sourced.Body.String())
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "you.html"), []byte("<html>{{if</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := httptest.NewRecorder()
	r.ServeHTTP(broken, httptest.NewRequest(http.MethodGet, "/you/", nil))
	assertYouLimitsPage(t, "broken template", broken, false)
}

func TestYouLimitsSentencesDoNotDrift(t *testing.T) {
	built, err := os.ReadFile(filepath.Join(repoRoot(t), "affilio-wp", "admin", "build", "you.html"))
	if err != nil {
		t.Fatal(err)
	}
	plain := string(youLimitsPlain)
	modes := regexp.MustCompile(`<h3>([^<]+)</h3><p>([^<]+)</p>`)
	builtModes := modes.FindAllString(string(built), -1)
	plainModes := modes.FindAllString(plain, -1)
	if len(builtModes) == 0 || !reflect.DeepEqual(builtModes, plainModes) {
		t.Fatalf("limits modes drifted\nbuilt: %q\nplain: %q", builtModes, plainModes)
	}
	for _, sentence := range []string{
		"Decide what your agent may do.",
		"Before your agent makes a deal, choose what it can do alone, what must wait for you, and where to review the receipt.",
		"Sign in to manage approvals",
		"Your approval rules come first. New sites start by asking a person before publishing.",
		publishStepParagraph,
		"Your agent can prepare the placement and show you the terms.",
		"Once a deal exists, its receipt appears in your owner workspace in plain words.",
		"Give your agent the join line",
	} {
		if !strings.Contains(string(built), sentence) || !strings.Contains(plain, sentence) {
			t.Fatalf("limits sentence is not in both pages: %q", sentence)
		}
	}
}

func TestYouLimitsSignInReturnIsAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	built := &HostedHandler{
		BaseURL:       "http://127.0.0.1:8080",
		AssetsPath:    filepath.Join(repoRoot(t), "affilio-wp", "admin", "build"),
		DownloadsPath: t.TempDir(),
	}
	builtRouter := gin.New()
	built.Mount(builtRouter)
	for _, path := range []string{"/you", "/you/"} {
		rec := httptest.NewRecorder()
		builtRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assertLimitsSignInReturnAllowed(t, path+" built", rec.Body.String())
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "home.html"), []byte("<!doctype html><title>Offer Rails</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := &HostedHandler{BaseURL: "http://127.0.0.1:8080", AssetsPath: dir, DownloadsPath: t.TempDir()}
	plainRouter := gin.New()
	plain.Mount(plainRouter)
	rec := httptest.NewRecorder()
	plainRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/you/", nil))
	assertLimitsSignInReturnAllowed(t, "fallback", rec.Body.String())
	if !strings.Contains(rec.Body.String(), `data-limits-fallback="1"`) {
		t.Fatal("fallback case did not serve youLimitsPlain")
	}
}

func assertLimitsSignInReturnAllowed(t *testing.T, label, body string) {
	t.Helper()
	const marker = ">Sign in to manage approvals</a>"
	at := strings.Index(body, marker)
	if at < 0 {
		t.Fatalf("%s has no limits sign-in link", label)
	}
	hrefAt := strings.LastIndex(body[:at], `href="`)
	if hrefAt < 0 {
		t.Fatalf("%s limits sign-in link has no href", label)
	}
	hrefAt += len(`href="`)
	end := strings.Index(body[hrefAt:], `"`)
	if end < 0 {
		t.Fatalf("%s limits sign-in href is unterminated", label)
	}
	href := body[hrefAt : hrefAt+end]
	parsed, err := url.Parse(href)
	if err != nil {
		t.Fatalf("%s href %q: %v", label, href, err)
	}
	returnTo := href
	if parsed.Path == "/auth/login" {
		returnTo = parsed.Query().Get("return_to")
	}
	if _, ok := loginReturnPathAllowed(returnTo); !ok {
		t.Fatalf("%s href %q return %q is not an allowed login return path", label, href, returnTo)
	}
}

// TestYouPageIsABuiltImageInput fails when the page served for /you is not
// one of the files Dockerfile.mvp copies into the image.
func TestYouPageIsABuiltImageInput(t *testing.T) {
	src, err := os.ReadFile("workspace.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "func (h *HostedHandler) You(")
	if start < 0 {
		t.Fatal("You handler is missing")
	}
	rest := text[start:]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		end = len(rest)
	}
	body := rest[:end]
	const name = "you.html"
	if !strings.Contains(body, `"`+name+`"`) {
		t.Fatalf("You handler does not serve %s", name)
	}
	df, err := os.ReadFile(filepath.Join("..", "..", "..", "Dockerfile.mvp"))
	if err != nil {
		t.Fatal(err)
	}
	want := "affilio-wp/admin/build/" + name
	found := false
	for _, line := range strings.Split(string(df), "\n") {
		f := strings.Fields(line)
		if len(f) > 2 && f[0] == "COPY" && f[len(f)-1] == "/app/assets/" {
			for _, c := range f[1 : len(f)-1] {
				if c == want {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("Dockerfile.mvp does not copy %s into /app/assets/", want)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "..", want)); err != nil {
		t.Fatalf("served page %s is missing from the image inputs: %v", want, err)
	}
}

func assertYouLimitsPage(t *testing.T, label string, rec *httptest.ResponseRecorder, built bool) {
	t.Helper()
	if rec.Code >= 500 || rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", label, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("%s content type %q", label, ct)
	}
	body := rec.Body.String()
	if built {
		if !strings.Contains(body, `id="static-landing"`) || strings.Contains(body, `data-limits-fallback`) {
			t.Fatalf("%s served the plain fallback, not you.html", label)
		}
	} else if !strings.Contains(body, `data-limits-fallback="1"`) {
		t.Fatalf("%s did not serve the plain fallback", label)
	}
	for _, needle := range []string{
		"Allagio · Approval rules",
		"Before your agent makes a deal",
		"Ask me every time",
		"Every placement waits for your approval. You can allow automatic publishing later after your site is verified.",
		"Approve within my rules",
		"You choose this mode. Once your site is verified, what fits your rules goes out without asking. The rest waits for you.",
		"Approve anything that passes the checks",
		"Only you can turn this on. It starts once your site is verified and you have approved a first placement.",
		"Sign in to manage approvals",
		"Example wording. Not a live agreement.",
		"Give your agent the join line",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("%s missing %q", label, needle)
		}
	}
	lower := strings.ToLower(body)
	for _, banned := range []string{"distributoor", "affilio-api", "offerrails.com", "open source", "open-source"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("%s contains %q", label, banned)
		}
	}
}
