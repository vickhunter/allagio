package handlers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"affilio-api/internal/config"
)

func TestD186PasteClients(t *testing.T) {
	root := orpRepoRoot(t)
	recordPath := filepath.Join(root, "docs", "internal", "d186", "clients.json")
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Date    string `json:"date"`
		Clients []struct {
			Name       string `json:"name"`
			Version    string `json:"version"`
			SnippetURL string `json:"snippet_url"`
			Snippet    string `json:"snippet"`
			Result     string `json:"result"`
			Reason     string `json:"reason"`
		} `json:"clients"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	dated, err := os.ReadFile(filepath.Join(root, "docs", "mcp.md"))
	if err != nil {
		t.Fatal(err)
	}
	embed, err := os.ReadFile(filepath.Join(root, "affilio-api", "internal", "handlers", "mcp_tested_clients.md"))
	if err != nil {
		t.Fatal(err)
	}
	copyPaths := []string{
		"docs/mcp.md",
		"ui/landing/src/agents/facts.mjs",
		"ui/landing/src/content.ts",
		"ui/landing/src/makers/App.tsx",
		"ui/landing/src/directory/prompt.mjs",
		"ui/landing/src/directory/Directory.tsx",
		"ui/landing/src/components/join-prompt.mjs",
		"affilio-api/internal/handlers/llms_archive.go",
		"affilio-wp/admin/build/landing-v9/llms-full.txt",
		"cli/README.md",
	}
	copy := map[string]string{}
	var all strings.Builder
	for _, rel := range copyPaths {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		copy[rel] = string(body)
		all.Write(body)
		all.WriteByte('\n')
	}
	namedIn := func(text, name string) bool {
		return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
	}

	t.Run("each named client: snippet from official docs, tools/list succeeds or marked untested", func(t *testing.T) {
		sawClaude := false
		sawCursor := false
		for _, client := range record.Clients {
			if !namedIn(all.String(), client.Name) {
				continue
			}
			if !strings.HasPrefix(client.SnippetURL, "https://") || client.Snippet == "" || client.Version == "" {
				t.Fatalf("%s missing an official snippet", client.Name)
			}
			if client.Result != "tools/list succeeded" && client.Result != "untested" {
				t.Fatalf("%s result %q", client.Name, client.Result)
			}
			if client.Name == "Claude Code" {
				sawClaude = client.Result == "tools/list succeeded"
			}
			if client.Name == "Cursor" {
				sawCursor = client.Result == "tools/list succeeded"
			}
		}
		if !sawClaude || !sawCursor {
			t.Fatal("Claude Code and Cursor are named and must have listed tools")
		}
	})

	t.Run("untested clients not named in copy", func(t *testing.T) {
		saw := false
		for _, client := range record.Clients {
			if client.Result != "untested" {
				continue
			}
			saw = true
			if client.Reason == "" {
				t.Fatalf("%s has no reason", client.Name)
			}
			for rel, body := range copy {
				if namedIn(body, client.Name) {
					t.Fatalf("%s is named in %s", client.Name, rel)
				}
			}
		}
		if !saw {
			t.Fatal("no untested client in the paste record")
		}
	})

	t.Run("docs/mcp.md has a dated list", func(t *testing.T) {
		if string(dated) != string(embed) {
			t.Fatal("docs/mcp.md drifted from the served section")
		}
		testedClients := string(dated)
		if at := strings.Index(testedClients, "## Tested clients"); at >= 0 {
			testedClients = testedClients[at:]
		}
		if !strings.Contains(mcpDoc, testedClients) {
			t.Fatal("served mcp.md dropped the dated list")
		}
		if !strings.Contains(string(dated), "| date | client | version | snippet source | result | tool count seen |") {
			t.Fatal("dated list header missing")
		}
		for _, client := range record.Clients {
			if client.Result != "tools/list succeeded" {
				continue
			}
			for _, needle := range []string{record.Date, client.Version, client.SnippetURL} {
				if !strings.Contains(string(dated), needle) {
					t.Fatalf("dated list missing %s", needle)
				}
			}
		}
		script, err := os.ReadFile(filepath.Join(root, "docs", "internal", "d186", "paste-clients.sh"))
		if err != nil {
			t.Fatal(err)
		}
		for _, needle := range []string{
			"sudo docker run --rm",
			"claude mcp add --transport http allagio",
			"agent mcp list-tools allagio",
			"codex mcp add allagio --url",
			"/v1/agent-tokens/revoke",
		} {
			if !strings.Contains(string(script), needle) {
				t.Fatalf("paste script missing %s", needle)
			}
		}
	})

	t.Run("self-hosted quick start uses the configured public base", func(t *testing.T) {
		body := config.ExpandPublicBase(mcpDoc, "https://self-hosted.example")
		start := strings.Index(body, "## Quick start")
		end := strings.Index(body, "## Tested clients")
		if start < 0 || end <= start {
			t.Fatal("quick start boundaries missing")
		}
		quick := body[start:end]
		if strings.Contains(quick, "https://allagio.dev") {
			t.Fatal("quick start still points at production")
		}
		for _, needle := range []string{"https://self-hosted.example/v1/agent-tokens", "https://self-hosted.example/mcp"} {
			if !strings.Contains(quick, needle) {
				t.Fatalf("quick start missing %s", needle)
			}
		}
	})

	t.Run("missing user-agent points to the fix", func(t *testing.T) {
		tryJS, err := os.ReadFile(filepath.Join(root, "cli", "lib", "try.mjs"))
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range []string{string(dated), mcpDoc, string(tryJS)} {
			if !strings.Contains(body, "1010") || !strings.Contains(body, "named User-Agent") {
				t.Fatal("1010 response does not point at a named User-Agent")
			}
		}
		if !strings.Contains(string(tryJS), "error code: 1010") && !strings.Contains(string(tryJS), "Cloudflare error 1010") {
			t.Fatal("cli does not recognize Cloudflare 1010")
		}
	})
}
