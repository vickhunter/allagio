package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLocalSignInPage(t *testing.T) {
	h := &HostedHandler{BaseURL: "http://127.0.0.1:8080"}
	r := gin.New()
	h.Mount(r)
	(&ORPHost{Hosted: h}).Mount(r)
	for _, path := range []string{"/auth/login", "/owner/", "/device?user_code=TEST", "/claim/example", "/owner/connect-site", "/auth/login?return_to=/oauth/authorize"} {
		for _, accept := range []string{"text/html", "application/json", "", "text/html;q=0, application/json"} {
			t.Run(path+" "+accept, func(t *testing.T) {
				target := path
				for i := 0; i < 4; i++ {
					req := httptest.NewRequest(http.MethodGet, target, nil)
					req.Header.Set("Accept", accept)
					got := httptest.NewRecorder()
					r.ServeHTTP(got, req)
					if got.Code == http.StatusFound || got.Code == http.StatusMovedPermanently {
						target = got.Header().Get("Location")
						continue
					}
					body := got.Body.String()
					if accept == "text/html" {
						if got.Code != http.StatusOK || !strings.Contains(got.Header().Get("Content-Type"), "text/html") || got.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, "<title>Sign-in isn't set up on this copy</title>") || !strings.Contains(body, "noindex") || !strings.Contains(body, "OIDC_ISSUER") || !strings.Contains(body, "POST /orp/join") || strings.Contains(body, "<script") {
							t.Fatalf("%d %v %s", got.Code, got.Header(), body)
						}
					} else if got.Code != http.StatusServiceUnavailable || !strings.Contains(got.Header().Get("Content-Type"), "application/json") || !strings.Contains(body, "sign-in is starting") {
						t.Fatalf("%d %v %s", got.Code, got.Header(), body)
					}
					return
				}
				t.Fatal("sign-in redirect loop")
			})
		}
	}
}

func TestSignInProviderDiscoveryKeepsStartingResponse(t *testing.T) {
	h := &HostedHandler{OwnerLoginConfigured: true}
	r := gin.New()
	r.GET("/auth/login", h.LoginStart)
	req := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
	req.Header.Set("Accept", "text/html")
	got := httptest.NewRecorder()
	r.ServeHTTP(got, req)
	if got.Code != http.StatusServiceUnavailable || !strings.Contains(got.Header().Get("Content-Type"), "application/json") || !strings.Contains(got.Body.String(), "sign-in is starting") {
		t.Fatalf("%d %v %s", got.Code, got.Header(), got.Body)
	}
}
