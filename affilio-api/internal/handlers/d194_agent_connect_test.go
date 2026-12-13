package handlers

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAgentConnectsInOneLine(t *testing.T) {
	root := repoRoot(t)
	lines := loadConnectLines(t, root)
	steps := featureSteps(t, filepath.Join(root, "scripts", "d194", "agent-connect.feature"))

	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, _, _, server := mountJoinTokens(t, db, 8)

	var home string
	var lastOut string
	for _, step := range steps {
		switch step {
		case "Given a local Allagio server":
			if server.URL == "" || strings.Contains(server.URL, "allagio.dev") {
				t.Fatalf("server %q", server.URL)
			}
		case "And a fresh shell with no client config":
			home = t.TempDir()
		case "When I paste the Claude Code connect line":
			lastOut = pasteConnectLine(t, root, home, lines["claudeConnectLine"], server.URL, "claude")
		case "When I paste the Cursor CLI connect line":
			lastOut = pasteConnectLine(t, root, home, lines["cursorConnectLine"], server.URL, "cursor")
			written, err := os.ReadFile(filepath.Join(home, ".cursor", "mcp.json"))
			if err != nil {
				t.Fatal(err)
			}
			text := string(written)
			if strings.Contains(text, "orat_") || !strings.Contains(text, "${env:ALLAGIO_TOKEN}") || strings.Contains(text, "allagio.dev") {
				t.Fatalf("mcp.json %s", text)
			}
		case "Then I see the MCP tool list":
			for _, name := range []string{"preview_revenue", "get_started"} {
				if !strings.Contains(lastOut, name) {
					t.Fatalf("tool list missing %s\n%s", name, lastOut)
				}
			}
			if strings.Contains(lastOut, "orat_") {
				t.Fatal("tool list echoed a bearer")
			}
		default:
			t.Fatalf("step is not executable: %q", step)
		}
	}
}

func loadConnectLines(t *testing.T, root string) map[string]string {
	t.Helper()
	cmd := exec.Command("node", "--input-type=module", "-e", `
import { claudeConnectLine, cursorConnectLine } from './ui/landing/src/agents/connect-lines.mjs'
process.stdout.write(JSON.stringify({ claudeConnectLine, cursorConnectLine }))
`)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("load connect lines: %v", err)
	}
	var lines map[string]string
	if err = json.Unmarshal(out, &lines); err != nil {
		t.Fatal(err)
	}
	if lines["claudeConnectLine"] == "" || lines["cursorConnectLine"] == "" {
		t.Fatalf("exports %#v", lines)
	}
	for name, line := range lines {
		if strings.Contains(line, "\n") {
			t.Fatalf("%s is not one line", name)
		}
		if strings.Contains(line, "export ") || strings.Contains(line, "orat_") {
			t.Fatalf("%s contains an export or a token", name)
		}
		if !strings.Contains(line, "https://allagio.dev/mcp") || !strings.Contains(line, "https://allagio.dev/v1/agent-tokens") {
			t.Fatalf("%s does not name the hosted MCP server and the keyless join", name)
		}
		assertCleanURLs(t, name, line)
	}
	if !strings.Contains(lines["claudeConnectLine"], "claude mcp add --transport http allagio ") || !strings.Contains(lines["claudeConnectLine"], `--header "Authorization: Bearer $token"`) {
		t.Fatalf("claude line %s", lines["claudeConnectLine"])
	}
	if !strings.Contains(lines["cursorConnectLine"], "agent mcp list-tools allagio") || !strings.Contains(lines["cursorConnectLine"], "${env:ALLAGIO_TOKEN}") || !strings.Contains(lines["cursorConnectLine"], "agent mcp enable allagio") {
		t.Fatalf("cursor line %s", lines["cursorConnectLine"])
	}
	return lines
}

func assertCleanURLs(t *testing.T, name, line string) {
	t.Helper()
	seen := regexp.MustCompile(`https://[^[:space:]'"]+`).FindAllString(line, -1)
	if len(seen) == 0 {
		t.Fatalf("%s has no URL", name)
	}
	for _, raw := range seen {
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Host != "allagio.dev" || parsed.RawQuery != "" || parsed.Fragment != "" {
			t.Fatalf("%s URL %s", name, raw)
		}
		lower := strings.ToLower(parsed.Path + " " + parsed.RawQuery)
		for _, banned := range []string{"utm_", "gclid", "fbclid", "ref=", "affiliate"} {
			if strings.Contains(lower, banned) {
				t.Fatalf("%s URL has %s", name, banned)
			}
		}
	}
}

func featureSteps(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	inScenario := false
	for _, line := range strings.Split(string(body), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "Scenario:") {
			if strings.TrimSpace(strings.TrimPrefix(trim, "Scenario:")) != "agent connects in one line" {
				t.Fatalf("scenario %q", trim)
			}
			inScenario = true
			continue
		}
		if !inScenario || trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, "Given ") || strings.HasPrefix(trim, "And ") || strings.HasPrefix(trim, "When ") || strings.HasPrefix(trim, "Then ") {
			steps = append(steps, trim)
			continue
		}
		t.Fatalf("unexecutable feature line %q", trim)
	}
	if len(steps) == 0 {
		t.Fatal("scenario has no steps")
	}
	return steps
}

func pasteConnectLine(t *testing.T, root, home, line, serverURL, kind string) string {
	t.Helper()
	if home == "" {
		t.Fatal("fresh shell was not prepared")
	}
	rewritten := strings.ReplaceAll(line, "https://allagio.dev", serverURL)
	if strings.Contains(rewritten, "allagio.dev") {
		t.Fatalf("rewritten %s line still names prod: %s", kind, rewritten)
	}
	cmd := exec.Command("bash", "-c", rewritten)
	cmd.Dir = home
	cmd.Env = []string{
		"HOME=" + home,
		"PATH=" + filepath.Join(root, "scripts", "d194", "harness") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"TMPDIR=" + t.TempDir(),
	}
	out, err := cmd.CombinedOutput()
	t.Logf("%s paste:\n%s", kind, out)
	if err != nil {
		t.Fatalf("%s paste: %v\n%s", kind, err, out)
	}
	return string(out)
}
