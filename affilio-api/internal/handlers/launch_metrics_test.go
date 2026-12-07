package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/preview"

	"github.com/gin-gonic/gin"
)

func TestLaunchMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()

	t.Run("preview with ref=test is counted in the test bucket", func(t *testing.T) {
		truncateLaunch(t, db)
		router := launchRouter(db)
		for i := 0; i < 3; i++ {
			rec := postLaunchPreview(router, "/api/preview?ref=test", "AllagioCLI/0.1.0 (+https://allagio.dev)")
			if rec.Code == http.StatusTooManyRequests {
				t.Fatalf("preview %d was rate limited", i)
			}
		}
		body := getMetrics(t, router)
		row := findCount(t, body, "preview", "test", "cli")
		if row.Count != 3 {
			t.Fatalf("test bucket count = %d, want 3 in %+v", row.Count, body.Counts)
		}
		rec := postLaunchPreview(router, "/api/preview?ref=mcp", "AllagioMCP/0.1.0")
		if rec.Code == http.StatusTooManyRequests {
			t.Fatal("mcp preview was rate limited")
		}
		body = getMetrics(t, router)
		mcp := findCount(t, body, "mcp_try", "mcp", "cli")
		if mcp.Count != 1 {
			t.Fatalf("mcp_try count = %d, want 1", mcp.Count)
		}
		postLaunchPreview(router, "/api/preview?ref=newsletter", "Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")
		body = getMetrics(t, router)
		other := findCount(t, body, "preview", "other", "browser")
		if other.Count != 1 {
			t.Fatalf("unknown ref count = %d, want 1 in other", other.Count)
		}
	})

	t.Run("signup keeps waitlist_by_ref", func(t *testing.T) {
		truncateLaunch(t, db)
		h := &HostedHandler{DB: db}
		page := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(page)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/you?ref=padova", nil)
		rememberLaunchRef(ctx)

		signup := httptest.NewRequest(http.MethodGet, "/auth/callback", nil)
		for _, cookie := range page.Result().Cookies() {
			signup.AddCookie(cookie)
		}
		signup.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = signup
		h.recordOwnerSignup(c, false)
		h.recordOwnerSignup(c, true)

		hn := httptest.NewRequest(http.MethodGet, "/auth/callback?ref=hn", nil)
		hn.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")
		c2, _ := gin.CreateTestContext(httptest.NewRecorder())
		c2.Request = hn
		h.recordOwnerSignup(c2, true)

		body := getMetrics(t, launchRouter(db))
		if body.WaitlistTotal != 2 {
			t.Fatalf("waitlist_total = %d, want 2", body.WaitlistTotal)
		}
		if body.WaitlistByRef["padova"] != 1 || body.WaitlistByRef["hn"] != 1 {
			t.Fatalf("waitlist_by_ref = %+v", body.WaitlistByRef)
		}
		row := findCount(t, body, "signup", "padova", "browser")
		if row.Count != 1 {
			t.Fatalf("signup counter = %d, want 1", row.Count)
		}
	})

	t.Run("no IP stored", func(t *testing.T) {
		sqlText, err := os.ReadFile(filepath.Join("..", "migrations", "070_launch_metrics.sql"))
		if err != nil {
			t.Fatal(err)
		}
		low := strings.ToLower(string(sqlText))
		for _, banned := range []string{"ip_address", "user_agent", "email", "client_ip"} {
			if strings.Contains(low, banned) {
				t.Fatalf("migration contains %s", banned)
			}
		}
		rows, err := db.Pool.Query(context.Background(), `
SELECT table_name || '.' || column_name
FROM information_schema.columns
WHERE table_schema = 'public' AND table_name IN ('launch_counters', 'launch_signups')
ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var columns []string
		for rows.Next() {
			var name string
			if err = rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			columns = append(columns, name)
			lowName := strings.ToLower(name)
			for _, banned := range []string{"ip", "user_agent", "email", "address"} {
				if strings.Contains(lowName, banned) {
					t.Fatalf("column %s looks like personal data", name)
				}
			}
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(columns, " ")
		for _, want := range []string{
			"launch_counters.day",
			"launch_counters.event",
			"launch_counters.ref",
			"launch_counters.caller_type",
			"launch_counters.count",
			"launch_signups.ref",
		} {
			if !strings.Contains(joined, want) {
				t.Fatalf("missing %s in %s", want, joined)
			}
		}
		var stored, signupRefs string
		err = db.Pool.QueryRow(context.Background(), `
SELECT COALESCE(string_agg(ref || ' ' || caller_type || ' ' || event, ' '), '')
FROM launch_counters`).Scan(&stored)
		if err != nil {
			t.Fatal(err)
		}
		err = db.Pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(ref, ' '), '') FROM launch_signups`).Scan(&signupRefs)
		if err != nil {
			t.Fatal(err)
		}
		ip := regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
		if ip.MatchString(stored) || ip.MatchString(signupRefs) {
			t.Fatalf("stored rows contain an IP: %q %q", stored, signupRefs)
		}
	})

	t.Run("team user-agent excluded", func(t *testing.T) {
		truncateLaunch(t, db)
		router := launchRouter(db)
		browser := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
		postLaunchPreview(router, "/api/preview?ref=padova", browser)
		for _, ua := range []string{
			"allagio-team-test/ci",
			"Playwright/1.49.0",
			"Mozilla/5.0 HeadlessChrome/120.0.0.0 Safari/537.36",
		} {
			postLaunchPreview(router, "/api/preview?ref=padova", ua)
		}
		body := getMetrics(t, router)
		real := findCount(t, body, "preview", "padova", "browser")
		if real.Count != 1 {
			t.Fatalf("browser count = %d, want 1", real.Count)
		}
		team := findCount(t, body, "preview", "padova", "team_test")
		if team.Count != 3 {
			t.Fatalf("team_test count = %d, want 3 in %+v", team.Count, body.Counts)
		}
	})

	t.Run("ref on the public pages is not on screen", func(t *testing.T) {
		h := &HostedHandler{
			DB:         db,
			AssetsPath: filepath.Join("..", "..", "..", "affilio-wp", "admin", "build"),
			BaseURL:    "https://allagio.dev",
		}
		router := gin.New()
		router.GET("/", h.Home)
		router.GET("/try", h.Try)
		router.GET("/you", h.You)
		for _, path := range []string{"/", "/try", "/you"} {
			plain := httptest.NewRecorder()
			tagged := httptest.NewRecorder()
			router.ServeHTTP(plain, httptest.NewRequest(http.MethodGet, path, nil))
			router.ServeHTTP(tagged, httptest.NewRequest(http.MethodGet, path+"?ref=padova", nil))
			if plain.Code != tagged.Code {
				t.Fatalf("%s status %d with ref, %d without", path, tagged.Code, plain.Code)
			}
			if plain.Body.String() != tagged.Body.String() {
				t.Fatalf("%s body changed when ref was set", path)
			}
			if strings.Contains(tagged.Body.String(), "ref=padova") || strings.Contains(tagged.Body.String(), "or_ref") {
				t.Fatalf("%s rendered the ref", path)
			}
			found := false
			for _, cookie := range tagged.Result().Cookies() {
				if cookie.Name == "or_ref" && cookie.Value == "padova" && cookie.HttpOnly {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s did not store the ref cookie: %s", path, tagged.Header().Get("Set-Cookie"))
			}
			bad := httptest.NewRecorder()
			router.ServeHTTP(bad, httptest.NewRequest(http.MethodGet, path+"?ref=Not_A_Ref", nil))
			if len(bad.Result().Cookies()) != 0 {
				t.Fatalf("%s stored an invalid ref", path)
			}
		}
	})
}

func launchRouter(db *database.DB) http.Handler {
	router := gin.New()
	previewHandler := &PreviewHandler{DB: db, Fetch: preview.Fetcher{}}
	router.POST("/api/preview", previewHandler.Preview)
	metrics := &LaunchMetrics{DB: db, AdminKey: "test-admin"}
	router.GET("/v1/launch-metrics", metrics.Get)
	return router
}

func postLaunchPreview(h http.Handler, path, ua string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"url":"https://127.0.0.1/nope"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", ua)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type metricsBody struct {
	Counts        []countRow       `json:"counts"`
	WaitlistTotal int64            `json:"waitlist_total"`
	WaitlistByRef map[string]int64 `json:"waitlist_by_ref"`
}

type countRow struct {
	Date       string `json:"date"`
	Event      string `json:"event"`
	Ref        string `json:"ref"`
	CallerType string `json:"caller_type"`
	Count      int64  `json:"count"`
}

func getMetrics(t *testing.T, h http.Handler) metricsBody {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/v1/launch-metrics", nil)
	req.Header.Set("X-Admin-Key", "test-admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status %d body %s", rec.Code, rec.Body.String())
	}
	var body metricsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func findCount(t *testing.T, body metricsBody, event, ref, caller string) countRow {
	t.Helper()
	for _, row := range body.Counts {
		if row.Event == event && row.Ref == ref && row.CallerType == caller {
			return row
		}
	}
	t.Fatalf("no count for %s/%s/%s in %+v", event, ref, caller, body.Counts)
	return countRow{}
}

func truncateLaunch(t *testing.T, db *database.DB) {
	t.Helper()
	if _, err := db.Pool.Exec(context.Background(), `TRUNCATE launch_counters, launch_signups`); err != nil {
		t.Fatal(err)
	}
}
