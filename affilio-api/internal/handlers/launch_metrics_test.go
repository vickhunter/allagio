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
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/entry"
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

func TestLaunchFunnelDemoRejectsInvalidRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	router := gin.New()
	router.GET("/v1/launch-metrics", (&LaunchMetrics{DB: db, AdminKey: "test-admin"}).Get)
	router.POST("/api/funnel/demo", LaunchDemo(db, nil))
	for _, tc := range []struct {
		name, contentType, body string
		status                  int
	}{
		{"form", "application/x-www-form-urlencoded", "tutorial_id=wp-staging&elapsed_ms=0", http.StatusUnsupportedMediaType},
		{"plain JSON", "text/plain", `{"tutorial_id":"wp-staging","elapsed_ms":0}`, http.StatusUnsupportedMediaType},
		{"empty", "application/json", "", http.StatusBadRequest},
		{"malformed", "application/json", "{", http.StatusBadRequest},
		{"blank tutorial", "application/json", `{"tutorial_id":" ","elapsed_ms":0}`, http.StatusBadRequest},
		{"non-string tutorial", "application/json", `{"tutorial_id":1,"elapsed_ms":0}`, http.StatusBadRequest},
		{"missing elapsed", "application/json", `{"tutorial_id":"wp-staging"}`, http.StatusBadRequest},
		{"negative elapsed", "application/json", `{"tutorial_id":"wp-staging","elapsed_ms":-1}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/funnel/demo", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
	assertFunnel(t, getMetrics(t, router), funnelCounts{}, funnelCounts{})
}

func TestLaunchFunnelDemo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	router := gin.New()
	metrics := &LaunchMetrics{DB: db, AdminKey: "test-admin"}
	router.GET("/v1/launch-metrics", metrics.Get)
	router.POST("/api/funnel/demo", LaunchDemo(db, NewIPRateLimiter(5, time.Minute)))
	assertFunnel(t, getMetrics(t, router), funnelCounts{}, funnelCounts{})

	for i, sample := range []struct{ query, cookie, header, ref, caller string }{
		{"?ref=LinkedIn", "test", "", "linkedin", "browser"},
		{"", "blog", "1", "blog", "team_test"},
		{"?ref=reddit", "", "false", "reddit", "browser"},
		{"?ref=test", "", "", "test", "browser"},
		{"?ref=test", "", "true", "test", "team_test"},
		{"?ref=hn", "", "", "", ""},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/funnel/demo"+sample.query, strings.NewReader(`{"tutorial_id":"wp-staging","elapsed_ms":1500}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set("X-Allagio-Team-Test", sample.header)
		if sample.cookie != "" {
			req.AddCookie(&http.Cookie{Name: launchRefCookie, Value: sample.cookie})
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if i == 5 {
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("rate-limited demo status = %d, want 429", rec.Code)
			}
			break
		}
		if rec.Code != http.StatusNoContent {
			t.Fatalf("demo status = %d, want 204", rec.Code)
		}
		if count := findCount(t, getMetrics(t, router), "demo", sample.ref, sample.caller).Count; count != 1 {
			t.Fatalf("demo %s/%s count = %d", sample.ref, sample.caller, count)
		}
	}
	assertFunnel(t, getMetrics(t, router), funnelCounts{"demo": 2}, funnelCounts{"demo": 3})

	for _, ref := range []string{"linkedin", "blog", "reddit"} {
		if err := db.RecordLaunchSignup(context.Background(), ref, "browser", time.Now()); err != nil {
			t.Fatalf("signup ref %s: %v", ref, err)
		}
	}
	b := getMetrics(t, router)
	if b.WaitlistTotal != 3 || b.WaitlistByRef["linkedin"] != 1 || b.WaitlistByRef["blog"] != 1 || b.WaitlistByRef["reddit"] != 1 {
		t.Fatalf("signup counts = %+v", b)
	}
	assertFunnel(t, b, funnelCounts{"demo": 2}, funnelCounts{"demo": 3})
}

func TestLaunchFunnelRealHooks(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, router := newStepModeRouter(db, entry.LiveClaimChecker{})
	metrics := &LaunchMetrics{DB: db, AdminKey: "test-admin"}
	router.GET("/v1/launch-metrics", metrics.Get)
	router.POST("/api/funnel/demo", LaunchDemo(db, nil))
	_, siteID, key := signupPublisher(t, router, "funnel@example.com", "funnel.example")
	makerID, offerID := seedListedOffer(t, db, "funnel-maker-key", "funnel-maker@example.com", "CodeLens")
	propose := func(path, ref, team string) int {
		rec, _ := postJSON(t, router, http.MethodPost, "/v1/placements?ref="+ref, map[string]any{
			"offer_id": offerID, "surface_url": "https://funnel.example/" + path, "context": stepArticle("CodeLens"), "copy": stepCopy,
		}, map[string]string{"X-API-Key": key, "X-Allagio-Team-Test": team})
		return rec.Code
	}
	if got := propose("external", "linkedin", ""); got != http.StatusCreated {
		t.Fatalf("external proposal status = %d", got)
	}
	if got := propose("external", "linkedin", ""); got != http.StatusConflict {
		t.Fatalf("repeat proposal status = %d", got)
	}
	if got := propose("team", "blog", "true"); got != http.StatusCreated {
		t.Fatalf("team proposal status = %d", got)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	mcpRouter := gin.New()
	mcpRouter.POST("/v1/mcp", (&MCPHandler{LoopbackURL: server.URL}).Receive)
	mcp, _ := postJSON(t, mcpRouter, http.MethodPost, "/v1/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": "prepare_placement", "arguments": map[string]any{
				"offer_id": offerID, "surface_url": "https://funnel.example/mcp", "context": stepArticle("CodeLens"), "copy": stepCopy,
			},
		},
	}, map[string]string{"X-API-Key": key, "X-Allagio-Team-Test": "1"})
	if mcp.Code != http.StatusOK || findCount(t, getMetrics(t, router), "proposal", "direct", "team_test").Count != 1 {
		t.Fatalf("MCP team proposal: %d %s", mcp.Code, mcp.Body.String())
	}

	markPaid := func(id, ref string) (*httptest.ResponseRecorder, map[string]any) {
		return postJSON(t, router, http.MethodPost, "/v1/payout-batches/"+id+"/mark-paid?ref="+ref,
			map[string]any{"provider_reference": "bank-reference"}, map[string]string{"X-Admin-Key": "test-admin"})
	}
	pending := insertPaidPayout(t, db, siteID, makerID, "pending", "live")
	held, body := markPaid(pending, "test")
	if held.Code != http.StatusAccepted {
		t.Fatalf("held live payout: %d %s", held.Code, held.Body.String())
	}
	assertFunnel(t, getMetrics(t, router), funnelCounts{"proposal": 1}, funnelCounts{"proposal": 2})
	approveStep(t, router, body["approval_id"].(string))

	putStepModes(t, router, key, map[string]any{"payout": "auto"})
	maker, cookie := testOwnerSession(t, h, "funnel-maker", "funnel-owner@example.com")
	if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET maker_id=$2 WHERE id=$1`, maker.ID, makerID); err != nil {
		t.Fatal(err)
	}
	live := insertPaidPayout(t, db, siteID, makerID, "pending", "live")
	reported, _ := serveOwner(t, router, h, cookie, maker.CSRF, http.MethodPost, "/owner/api/payments/"+live+"/report?ref=test",
		map[string]any{"sent": true, "reference": "maker-transfer"})
	if reported.Code != http.StatusOK {
		t.Fatalf("report live payout: %d %s", reported.Code, reported.Body.String())
	}
	pending = insertPaidPayout(t, db, siteID, makerID, "pending", "live")
	if rec, _ := markPaid(pending, "reddit"); rec.Code != http.StatusOK {
		t.Fatalf("mark live payout: %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := markPaid(pending, "reddit"); rec.Code != http.StatusNotFound {
		t.Fatalf("retry paid payout: %d %s", rec.Code, rec.Body.String())
	}
	testPayout := insertPaidPayout(t, db, siteID, makerID, "pending", "test")
	if rec, _ := markPaid(testPayout, "reddit"); rec.Code != http.StatusOK {
		t.Fatalf("mark test payout: %d %s", rec.Code, rec.Body.String())
	}
	assertFunnel(t, getMetrics(t, router), funnelCounts{"proposal": 1, "payment": 1}, funnelCounts{"proposal": 2, "payment": 2})

	if _, err := db.Pool.Exec(context.Background(), `ALTER TABLE launch_counters RENAME TO unavailable_launch_counters`); err != nil {
		t.Fatal(err)
	}
	if rec, _ := postJSON(t, router, http.MethodPost, "/api/funnel/demo", gin.H{"tutorial_id": "wp-staging", "elapsed_ms": 0}, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("metrics failure affected demo: %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := markPaid(insertPaidPayout(t, db, siteID, makerID, "pending", "live"), "reddit"); rec.Code != http.StatusOK {
		t.Fatalf("metrics failure affected payout: %d %s", rec.Code, rec.Body.String())
	}
	if got := propose("metrics-unavailable", "linkedin", ""); got != http.StatusCreated {
		t.Fatalf("metrics failure affected proposal: %d", got)
	}
}

type funnelCounts map[string]int64

func assertFunnel(t *testing.T, body metricsBody, external, team funnelCounts) {
	t.Helper()
	for label, expected := range map[string]funnelCounts{"external": external, "team_test": team} {
		actual := body.Funnel[label]
		if len(actual) != 3 {
			t.Fatalf("%s funnel stages = %+v", label, actual)
		}
		for _, stage := range []string{"demo", "proposal", "payment"} {
			if count, ok := actual[stage]; !ok || count != expected[stage] {
				t.Fatalf("%s %s = %d (present: %t), want %d", label, stage, count, ok, expected[stage])
			}
		}
	}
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
	Counts        []countRow              `json:"counts"`
	WaitlistTotal int64                   `json:"waitlist_total"`
	WaitlistByRef map[string]int64        `json:"waitlist_by_ref"`
	Funnel        map[string]funnelCounts `json:"funnel"`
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
