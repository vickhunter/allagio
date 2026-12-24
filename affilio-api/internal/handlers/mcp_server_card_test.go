package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/dcp"
	"github.com/gin-gonic/gin"
)

func TestMCPServerCard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/.well-known/mcp/server-card.json", ServeMCPServerCard("https://allagio.dev"))

	res := httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/.well-known/mcp/server-card.json", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("status %d body %s", res.Code, res.Body.String())
	}
	if ct := res.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type %q", ct)
	}
	var card struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"version"`
		Endpoint    string `json:"endpoint"`
		Transport   string `json:"transport"`
		Auth        struct {
			Type string `json:"type"`
		} `json:"auth"`
		Tools      []string `json:"tools"`
		Repository struct {
			URL string `json:"url"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if card.Name != dcp.RegistryName || card.Description != dcp.RegistryDescription || card.Version != dcp.RegistryVersion {
		t.Fatalf("identity %+v", card)
	}
	if card.Endpoint != "https://allagio.dev/mcp" || card.Transport != dcp.RegistryTransport {
		t.Fatalf("endpoint %s transport %s", card.Endpoint, card.Transport)
	}
	if card.Auth.Type != "bearer" || card.Repository.URL != dcp.RegistryRepository {
		t.Fatalf("auth/repo %+v", card)
	}
	want := dcp.CatalogToolNames()
	if strings.Join(card.Tools, "\n") != strings.Join(want, "\n") {
		t.Fatalf("tools drifted\n got %v\nwant %v", card.Tools, want)
	}
}

func TestMCPServerCardUsesRequestHostWithoutPublicBase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/.well-known/mcp/server-card.json", ServeMCPServerCard(""))
	req := httptest.NewRequest(http.MethodGet, "/.well-known/mcp/server-card.json", nil)
	req.Host = "127.0.0.1:8080"
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}
	var card struct {
		Endpoint string         `json:"endpoint"`
		Auth     map[string]any `json:"auth"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if card.Endpoint != "http://127.0.0.1:8080/mcp" {
		t.Fatalf("endpoint %s", card.Endpoint)
	}
	if _, ok := card.Auth["oauth"]; ok {
		t.Fatalf("oauth advertised without a public base: %#v", card.Auth)
	}
}
