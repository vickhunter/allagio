package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

// The 429 body names the remedy. A caller who only sees "exceeded" cannot tell
// whether to wait a minute or until tomorrow.
func TestRateLimitReturns429WithTheFix(t *testing.T) {
	t.Run("rate limit returns 429 with the fix", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		const minuteFix = "Wait a minute, then retry from this address."
		const dailyFix = "This address is at the daily cap. Retry tomorrow."

		previewLimiter := NewIPRateLimiter(1, time.Minute)
		preview := &PreviewHandler{Limiter: previewLimiter}
		previewRouter := newPreviewRouter(preview)
		first := postPreview(t, previewRouter, `{"url":"not a url"}`, "198.51.100.40:9")
		if first.Code != http.StatusBadRequest {
			t.Fatalf("first preview: %d %s", first.Code, first.Body.String())
		}
		blockedPreview := postPreview(t, previewRouter, `{"url":"https://example.com/"}`, "198.51.100.40:9")
		if blockedPreview.Code != http.StatusTooManyRequests || blockedPreview.Header().Get("Retry-After") != "60" || !strings.Contains(blockedPreview.Body.String(), minuteFix) || !strings.Contains(blockedPreview.Body.String(), `"code":"rate_limited"`) {
			t.Fatalf("preview cap: %d retry %q %s", blockedPreview.Code, blockedPreview.Header().Get("Retry-After"), blockedPreview.Body.String())
		}

		revenueLimiter := NewIPRateLimiter(1, time.Minute)
		revenue := gin.New()
		revenue.POST("/v1/revenue/preview", func(c *gin.Context) {
			if LimitPreviewRevenue(c, revenueLimiter) {
				return
			}
			c.Status(http.StatusNoContent)
		})
		open, _ := postJSON(t, revenue, http.MethodPost, "/v1/revenue/preview", map[string]any{"context": "hello"}, nil)
		if open.Code != http.StatusNoContent {
			t.Fatalf("revenue open: %d %s", open.Code, open.Body.String())
		}
		blockedRevenue, _ := postJSON(t, revenue, http.MethodPost, "/v1/revenue/preview", map[string]any{"context": "hello"}, nil)
		if blockedRevenue.Code != http.StatusTooManyRequests || blockedRevenue.Header().Get("Retry-After") != "60" || !strings.Contains(blockedRevenue.Body.String(), "preview rate limit exceeded. "+minuteFix) {
			t.Fatalf("revenue cap: %d retry %q %s", blockedRevenue.Code, blockedRevenue.Header().Get("Retry-After"), blockedRevenue.Body.String())
		}

		db, cleanup := setupTestDB(t)
		defer cleanup()
		limiter := NewIPRateLimiter(1, time.Minute)
		entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", TokenLimiter: limiter, AddressKey: testAddressKey}
		router := gin.New()
		router.POST("/v1/agent-tokens", entry.CreateAgentToken)
		host := &ORPHost{Entry: entry}
		host.Mount(router)

		mint, _ := postJSON(t, router, http.MethodPost, "/v1/agent-tokens", map[string]any{}, nil)
		if mint.Code != http.StatusCreated {
			t.Fatalf("mint: %d %s", mint.Code, mint.Body.String())
		}
		again, _ := postJSON(t, router, http.MethodPost, "/v1/agent-tokens", map[string]any{}, nil)
		if again.Code != http.StatusTooManyRequests || again.Header().Get("Retry-After") != "60" || !strings.Contains(again.Body.String(), minuteFix) {
			t.Fatalf("token cap: %d retry %q %s", again.Code, again.Header().Get("Retry-After"), again.Body.String())
		}
		join, _ := postJSON(t, router, http.MethodPost, "/orp/join", map[string]any{}, nil)
		if join.Code != http.StatusTooManyRequests || !strings.Contains(join.Body.String(), minuteFix) || !strings.Contains(join.Body.String(), "Too many joins from this address") {
			t.Fatalf("join cap: %d %s", join.Code, join.Body.String())
		}

		daily := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
		dailyRouter := gin.New()
		dailyRouter.POST("/v1/agent-tokens", daily.CreateAgentToken)
		const dailyIP = "198.51.100.77"
		ipHash := services.HashClientAddress(testAddressKey, dailyIP)
		ctx := context.Background()
		for i := 0; i < database.AgentJoinDailyCap; i++ {
			n := strconv.Itoa(i)
			if _, err := db.CreateAgentJoinToken(ctx, services.HashAPIKey("d182-"+n), "orat_182", ipHash, "http://127.0.0.1:8080/mcp", "Agent", "join:d182:"+n, "join-d182-"+n+"@agents.invalid", nil); err != nil {
				t.Fatal(err)
			}
		}
		overReq := httptest.NewRequest(http.MethodPost, "/v1/agent-tokens", strings.NewReader(`{}`))
		overReq.RemoteAddr = dailyIP + ":9"
		overReq.Header.Set("Content-Type", "application/json")
		over := httptest.NewRecorder()
		dailyRouter.ServeHTTP(over, overReq)
		if over.Code != http.StatusTooManyRequests || !strings.Contains(over.Body.String(), dailyFix) || strings.Contains(over.Body.String(), minuteFix) {
			t.Fatalf("daily cap: %d %s", over.Code, over.Body.String())
		}
	})
}
