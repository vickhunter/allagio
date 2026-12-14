package handlers

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSelfHostedDocumentOrigins(t *testing.T) {
	const local = "http://127.0.0.1:8042"
	const public = "https://publication.example.test"
	assets := filepath.Join(repoRoot(t), "affilio-wp", "admin", "build")
	body := func(base, path string, enabled bool) string {
		t.Helper()
		entry := &AgentEntry{BaseURL: base, AssetsPath: assets, DocsUseBaseURL: enabled}
		owner := &HostedHandler{BaseURL: base, AssetsPath: assets, DocsUseBaseURL: enabled}
		orpHost := &ORPHost{Entry: entry}
		r := gin.New()
		entry.Mount(r)
		owner.Mount(r)
		orpHost.Mount(r)
		r.GET("/.well-known/allagio.json", ServeAllagioDiscovery(base))
		r.GET("/.well-known/dcp.json", ServeDCPDiscovery(base, enabled))
		r.GET("/.well-known/agent-card.json", ServeAgentCard(base))
		r.GET("/.well-known/mcp/server-card.json", ServeMCPServerCard(base))
		rec, _ := postJSON(t, r, http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	golden := map[string]string{
		"/llms.txt":             "d8cf57b9d1892d4a6e62dde2e07e0d36c3f1b9ffc377f342dbab71bb146ebe0f",
		"/llms-full.txt":        "05ae7f3fcaa29816cd91ac8890621df359fff20422338ff4530c4c1ef0923d18",
		"/skill.md":             "252ee95dd605e0059e35836ac3bccc5d1de6669663755f6931b5dd39fc32b14f",
		"/reference.md":         "fb614e08c9a666ddc7a512f95c6a295fe817f572ea16a16227c791c97e825c73",
		"/reference/":           "cff51323093f6ac7ff5c5e3169cc70cc54cd35fe052afbe86ee23ba76460ceba",
		"/sitemap.xml":          "bae4ad1e80cc3dacf9c21c75cee4efda0be56f086d5a9402443222e55f44b1b0",
		"/orp/spec":             "3a5464d7ac68efba7a6ca0ab03299724325b72654be979337e14b3aa708902f1",
		"/.well-known/orp.json": "267ce9bb01d5daf31d5972a428f5d8bf06ad25b11f57b03de5964d1ceca570ec",
		"/openapi.json":         "edd103ffa4b0870270f240ef6c4da7de80fb93a149afb04c26efbadd5529d1f8",
	}
	for _, path := range []string{"/llms.txt", "/llms-full.txt", "/skill.md", "/reference.md", "/reference/", "/sitemap.xml", "/orp/spec", "/.well-known/orp.json", "/.well-known/allagio.json", "/.well-known/dcp.json", "/.well-known/agent-card.json", "/.well-known/mcp/server-card.json", "/openapi.json"} {
		off, got := body(local, path, false), body(local, path, true)
		if want := golden[path]; want != "" && fmt.Sprintf("%x", sha256.Sum256([]byte(off))) != want {
			t.Errorf("%s changed with the flag off", path)
		}
		if !strings.Contains(got, local) || strings.Contains(got, "https://offer-rails.onrender.com") || strings.Contains(got, "https://allagio.dev") {
			t.Errorf("%s: not exclusively local", path)
		}
		if body(public, path, false) != body(public, path, true) {
			t.Errorf("%s changed for public base", path)
		}
	}
	for _, path := range []string{"/", "/orp/schemas/envelope.schema.json"} {
		if off, on := body(local, path, false), body(local, path, true); off != on {
			t.Errorf("%s changed: %s", path, fmt.Sprintf("%x", sha256.Sum256([]byte(on))))
		}
	}
}
