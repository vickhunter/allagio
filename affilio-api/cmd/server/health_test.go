package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHealthReportsCommit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("RENDER_GIT_COMMIT", "abc123def")
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "rail-ignored")

	r := gin.New()
	r.GET("/health", healthHandler(true))
	r.GET("/v1/health", healthHandler(false))

	for _, path := range []string{"/health", "/v1/health"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["status"] != "ok" || body["site_installation_registration"] != true || body["commit"] != "abc123def" {
			t.Fatalf("%s body: %s", path, rec.Body.String())
		}
		wantNative := path == "/health"
		if body["native_distribution"] != wantNative {
			t.Fatalf("%s native_distribution: %v", path, body["native_distribution"])
		}
	}

	t.Setenv("RENDER_GIT_COMMIT", "")
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["commit"] != "unknown" {
		t.Fatalf("fallback commit: %v", body["commit"])
	}
}

func TestDockerfilesBakeCommit(t *testing.T) {
	for _, path := range dockerfilePaths() {
		text := readDockerfile(t, path)
		if !strings.Contains(text, "ARG GIT_COMMIT=unknown") || !strings.Contains(text, "-X affilio-api/internal/version.commit=${GIT_COMMIT}") {
			t.Fatalf("%s does not inject the commit ldflag", path)
		}
	}
}

func TestDockerfileMCPCatalogRules(t *testing.T) {
	for _, path := range dockerfilePaths() {
		text := readDockerfile(t, path)
		if !strings.Contains(text, "USER app") || strings.Contains(text, "USER root") {
			t.Fatalf("%s does not run as the non-root app user", path)
		}
		if !strings.Contains(text, `CMD ["/bin/affilio"]`) && !strings.Contains(text, `ENTRYPOINT ["/bin/affilio"]`) {
			t.Fatalf("%s has no explicit process", path)
		}
		for _, label := range []string{
			"org.opencontainers.image.title",
			"org.opencontainers.image.description",
			"org.opencontainers.image.source",
			"org.opencontainers.image.url",
			"org.opencontainers.image.licenses",
		} {
			if !strings.Contains(text, label) {
				t.Fatalf("%s missing label %s", path, label)
			}
		}
		for _, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "ENV ") {
				continue
			}
			upper := strings.ToUpper(trimmed)
			for _, banned := range []string{"SECRET", "PASSWORD", "TOKEN", "API_KEY", "PRIVATE_KEY"} {
				if strings.Contains(upper, banned) {
					t.Fatalf("%s bakes a secret-like env: %s", path, trimmed)
				}
			}
		}
	}
}

func dockerfilePaths() []string {
	return []string{"../../Dockerfile", "../../../Dockerfile.mvp"}
}

func readDockerfile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
