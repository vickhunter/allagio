package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestLoadModeUsesTheForwardedAddressFromLoopbackOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	entry := &AgentEntry{LoadMode: true}
	loopback := forwardedRequest("127.0.0.1:9", "203.0.113.8, 198.51.100.4")
	if got := entry.joinClientIP(loopback); got != "198.51.100.4" {
		t.Fatalf("loopback peer got %s", got)
	}
	public := forwardedRequest("203.0.113.9:9", "198.51.100.4")
	if got := entry.joinClientIP(public); got == "198.51.100.4" {
		t.Fatal("a non-loopback peer must not choose the forwarded address")
	}
	off := &AgentEntry{}
	if got := off.joinClientIP(loopback); got == "198.51.100.4" {
		t.Fatal("load mode off must ignore the forwarded address")
	}

	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	preview := &PreviewHandler{
		Limiter:  NewIPRateLimiter(1, time.Minute),
		LoadMode: true,
	}
	r.POST("/api/preview", preview.Preview)
	first := postLoadPreview(r, "127.0.0.1:11", "198.51.100.1")
	if first.Code != http.StatusBadRequest {
		t.Fatalf("first status %d body %s", first.Code, first.Body.String())
	}
	second := postLoadPreview(r, "127.0.0.1:11", "198.51.100.1")
	if second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") != "60" {
		t.Fatalf("second status %d retry %q", second.Code, second.Header().Get("Retry-After"))
	}
	other := postLoadPreview(r, "127.0.0.1:11", "198.51.100.2")
	if other.Code == http.StatusTooManyRequests {
		t.Fatal("a second documentation address must get its own bucket")
	}
	spoofed := postLoadPreview(r, "203.0.113.9:11", "198.51.100.3")
	again := postLoadPreview(r, "203.0.113.9:11", "198.51.100.4")
	if again.Code != http.StatusTooManyRequests {
		t.Fatalf("non-loopback peers share the socket bucket, second status %d", again.Code)
	}
	if spoofed.Code == http.StatusTooManyRequests {
		t.Fatal("the first public peer request should be allowed")
	}
}

func forwardedRequest(remote, forwarded string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/agent-tokens", nil)
	c.Request.RemoteAddr = remote
	c.Request.Header.Set("X-Forwarded-For", forwarded)
	return c
}

func postLoadPreview(r http.Handler, remote, forwarded string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/preview", strings.NewReader(`{"url":"not a url"}`))
	req.RemoteAddr = remote
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", forwarded)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}
