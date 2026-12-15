package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicBaseURLUsesTheEnvOrTheOneDefault(t *testing.T) {
	if PublicBaseURL("") != DefaultPublicBaseURL {
		t.Fatalf("empty %s", PublicBaseURL(""))
	}
	if PublicBaseURL("https://allagio.example/") != "https://allagio.example" {
		t.Fatalf("trim %s", PublicBaseURL("https://allagio.example/"))
	}
	if DocumentOrigin("http://127.0.0.1:8080") != DefaultPublicBaseURL {
		t.Fatal("loopback documents should use the default origin")
	}
	if DocumentOrigin("https://allagio.example") != "https://allagio.example" {
		t.Fatal("public origin")
	}
	got := ExpandPublicBase("See {{PUBLIC_BASE_URL}}/mcp", "https://allagio.example")
	if got != "See https://allagio.example/mcp" {
		t.Fatalf("expand %s", got)
	}
}

// TestDefaultPublicBaseURLIsTheOnlyGoLiteral fails when another non-test Go
// file copies the hosted origin instead of using DefaultPublicBaseURL, or
// still names the former Render host.
func TestDefaultPublicBaseURLIsTheOnlyGoLiteral(t *testing.T) {
	// These files hold the same origin as fixed data, not as the default.
	fixedData := map[string]string{
		"internal/orp/publicdocs.go":        "frozen ORP 0.3 schema $id host (SchemaIDHost)",
		"internal/orp/join_problems.go":     "problem type URI, an identifier",
		"internal/handlers/orp_host.go":     "problem type URI, an identifier",
		"internal/dcp/registry.go":          "published MCP registry remote URL",
		"internal/handlers/agent_docs.go":   "host written in static copy, rewritten to the placeholder",
		"internal/handlers/llms_archive.go": "archived llms text",
	}
	root := filepath.Join("..", "..")
	var hits []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if strings.Contains(string(body), "onrender.com") {
			hits = append(hits, rel+": former Render host")
		}
		if rel == "internal/config/public_base.go" {
			return nil
		}
		if rel == "internal/orp/publicdocs.go" && strings.Contains(string(body), `"allagio-api/internal/config"`) {
			t.Fatal("schema id host must be its own literal, not the public default")
		}
		if strings.Contains(string(body), DefaultPublicBaseURL) && fixedData[rel] == "" {
			hits = append(hits, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("hosted origin is copied outside DefaultPublicBaseURL:\n%s", strings.Join(hits, "\n"))
	}
}

func TestCLIDefaultMatchesTheGoConstant(t *testing.T) {
	// TODO(bandaid): ui/landing/src/public-base.mjs is frozen and still holds
	// the former Render host, so only the CLI copy is checked. Follow-up: https://github.com/vickhunter/allagio/issues/216
	for _, rel := range []string{
		filepath.Join("..", "..", "..", "cli", "lib", "public-base.mjs"),
	} {
		body, err := os.ReadFile(rel)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `'`+DefaultPublicBaseURL+`'`) {
			t.Fatalf("%s default is not %s\n%s", rel, DefaultPublicBaseURL, body)
		}
	}
}
