package handlers

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"affilio-api/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestHostedMCPCORS(t *testing.T) {
	const requested = "Mcp-Session-Id, MCP-Protocol-Version, Authorization, Content-Type"
	r := gin.New()
	r.Use(middleware.CORS("https://allagio.dev"))
	h := &HostedHandler{BaseURL: "https://allagio.dev"}
	h.Mount(r)
	checkMCPCORS(t, r, mcpInitializeRequest(""), http.StatusUnauthorized)

	for _, origin := range []string{"https://claude.ai", "https://chatgpt.com"} {
		t.Run(origin, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
			req.Header.Set("Origin", origin)
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", requested)
			checkMCPCORS(t, r, req, http.StatusNoContent)

			post := mcpInitializeRequest("")
			post.Header.Set("Origin", origin)
			checkMCPCORS(t, r, post, http.StatusUnauthorized)
		})
	}

	for _, tc := range []struct{ path, origin string }{
		{"/mcp", "https://claude.ai.example"},
		{"/v1/mcp", "https://claude.ai"},
	} {
		req := httptest.NewRequest(http.MethodOptions, tc.path, nil)
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s allowed %q for %s", tc.path, got, tc.origin)
		}
	}
	post := mcpInitializeRequest("")
	post.Header.Set("Origin", "https://claude.ai.example")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, post)
	if rec.Code != http.StatusForbidden {
		t.Errorf("untrusted origin got %d, want 403", rec.Code)
	}
}

func TestHostedMCPCORSAuthenticated(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	r.Use(middleware.CORS("https://allagio.dev"))
	h := &HostedHandler{DB: db, BaseURL: "https://allagio.dev"}
	h.Mount(r)
	entry := &AgentEntry{DB: db, BaseURL: h.BaseURL, AddressKey: testAddressKey}
	r.POST("/v1/agent-tokens", entry.CreateAgentToken)
	token, _ := mintJoin(t, r)
	req := mcpInitializeRequest(token)
	req.Header.Set("Origin", "https://chatgpt.com")
	checkMCPCORS(t, r, req, http.StatusOK)
}

func checkMCPCORS(t *testing.T, r http.Handler, req *http.Request, status int) {
	t.Helper()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Errorf("%s got %d, want %d", req.Method, rec.Code, status)
	}
	headers := rec.Result().Header
	if got := headers.Get("Access-Control-Allow-Origin"); got == "" || (got != req.Header.Get("Origin") && got != "*") {
		t.Errorf("unexpected allowed origin %q", got)
	}
	if got := headers.Get("Access-Control-Expose-Headers"); got != "Mcp-Session-Id" {
		t.Errorf("exposed headers %q", got)
	}
	allowed := strings.Split(headers.Get("Access-Control-Allow-Headers"), ",")
	for _, name := range []string{"Mcp-Session-Id", "MCP-Protocol-Version", "Authorization", "Content-Type", "X-API-Key"} {
		if !slices.ContainsFunc(allowed, func(h string) bool { return strings.EqualFold(strings.TrimSpace(h), name) }) {
			t.Errorf("allowed headers missing %s", name)
		}
	}
}
