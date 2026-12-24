package handlers

import (
	"bytes"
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
	var invalidBefore []byte
	for _, step := range steps {
		switch step {
		case "Given a local Allagio server":
			if server.URL == "" || strings.Contains(server.URL, "allagio.dev") {
				t.Fatalf("server %q", server.URL)
			}
		case "And a fresh shell with no client config":
			home = t.TempDir()
		case "And Cursor already has another MCP server configured":
			writeOtherCursorServer(t, home)
		case "When I paste the Claude Code connect line", "When I paste the Claude Code connect line again":
			lastOut = pasteConnectLine(t, root, home, lines["claudeConnectLine"], server.URL, "claude")
		case "When I list Claude tools in a later session from another directory":
			lastOut = claudeLaterSession(t, root, home, server.URL)
		case "When I paste the Cursor CLI connect line", "When I paste the Cursor CLI connect line again":
			lastOut = pasteConnectLine(t, root, home, lines["cursorConnectLine"], server.URL, "cursor")
			assertCursorMerged(t, home, server.URL+"/mcp")
		case "And the other MCP server is still configured":
			assertOtherCursorServer(t, home)
		case "When I list Cursor tools in a later session":
			lastOut = runHarness(t, root, home, "agent", "mcp", "list-tools", "allagio")
		case "Then I see the MCP tool list":
			for _, name := range []string{"preview_revenue", "get_started"} {
				if !strings.Contains(lastOut, name) {
					t.Fatalf("tool list missing %s\n%s", name, lastOut)
				}
			}
			if strings.Contains(lastOut, "orat_") {
				t.Fatal("tool list echoed a bearer")
			}
		case "When I paste the Cursor CLI connect line over invalid JSON":
			path := filepath.Join(home, ".cursor", "mcp.json")
			invalidBefore = []byte("{not json\n")
			if err := os.WriteFile(path, invalidBefore, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := runConnectLine(t, root, home, lines["cursorConnectLine"], server.URL); err == nil {
				t.Fatal("invalid mcp.json was accepted")
			}
		case "Then the invalid Cursor config is left unchanged":
			got, err := os.ReadFile(filepath.Join(home, ".cursor", "mcp.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, invalidBefore) {
				t.Fatalf("invalid mcp.json changed to %q", got)
			}
		default:
			t.Fatalf("step is not executable: %q", step)
		}
	}
}

func writeOtherCursorServer(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, ".cursor")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte("{\n  \"extra\": true,\n  \"mcpServers\": {\n    \"other\": {\n      \"url\": \"http://127.0.0.1:9/mcp\",\n      \"command\": \"keep\"\n    }\n  }\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "mcp.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertCursorMerged(t *testing.T, home, mcpURL string) {
	t.Helper()
	cfg := readCursorConfig(t, home)
	allagio, _ := cfg["mcpServers"].(map[string]any)["allagio"].(map[string]any)
	headers, _ := allagio["headers"].(map[string]any)
	auth, _ := headers["Authorization"].(string)
	if allagio["url"] != mcpURL || !strings.HasPrefix(auth, "Bearer orat_") || strings.Contains(auth, "${") || strings.Contains(auth, "ALLAGIO_TOKEN") {
		t.Fatal("allagio entry did not store the bearer")
	}
	assertOtherCursorServer(t, home)
}

func assertOtherCursorServer(t *testing.T, home string) {
	t.Helper()
	cfg := readCursorConfig(t, home)
	if cfg["extra"] != true {
		t.Fatal("top-level Cursor config key was dropped")
	}
	other, _ := cfg["mcpServers"].(map[string]any)["other"].(map[string]any)
	if other["url"] != "http://127.0.0.1:9/mcp" || other["command"] != "keep" {
		t.Fatal("the other MCP server did not survive")
	}
}

func readCursorConfig(t *testing.T, home string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, ".cursor", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Extra      bool                       `json:"extra"`
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	out := map[string]any{"extra": cfg.Extra, "mcpServers": map[string]any{}}
	servers := out["mcpServers"].(map[string]any)
	for name, rawServer := range cfg.MCPServers {
		var server map[string]any
		if err = json.Unmarshal(rawServer, &server); err != nil {
			t.Fatal(err)
		}
		servers[name] = server
	}
	return out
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
		if strings.Contains(line, "export ") || strings.Contains(line, "orat_") || strings.Contains(line, "${env:ALLAGIO_TOKEN}") {
			t.Fatalf("%s contains an export, a token, or an env placeholder", name)
		}
		if !strings.Contains(line, "https://allagio.dev/mcp") || !strings.Contains(line, "https://allagio.dev/v1/agent-tokens") {
			t.Fatalf("%s does not name the hosted MCP server and the keyless join", name)
		}
		assertCleanURLs(t, name, line)
	}
	claude := lines["claudeConnectLine"]
	if strings.Count(claude, "--scope user") != 2 || !strings.Contains(claude, "claude mcp remove allagio --scope user") || !strings.Contains(claude, "claude mcp add --transport http allagio ") || !strings.Contains(claude, `--header "Authorization: Bearer $token"`) {
		t.Fatalf("claude line %s", claude)
	}
	cursor := lines["cursorConnectLine"]
	if !strings.Contains(cursor, "json.load") || !strings.Contains(cursor, "os.replace") || !strings.Contains(cursor, "agent mcp enable allagio") || !strings.Contains(cursor, "agent mcp list-tools allagio") || strings.Contains(cursor, "ALLAGIO_TOKEN=") {
		t.Fatalf("cursor line %s", cursor)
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
	out, err := runConnectLine(t, root, home, line, serverURL)
	t.Logf("%s paste:\n%s", kind, out)
	if err != nil {
		t.Fatalf("%s paste: %v\n%s", kind, err, out)
	}
	return string(out)
}

func claudeLaterSession(t *testing.T, root, home, serverURL string) string {
	t.Helper()
	other := t.TempDir()
	if other == home {
		t.Fatal("later session stayed in the directory where the line was pasted")
	}
	listed := runHarnessIn(t, root, home, other, "claude", "mcp", "list")
	if strings.Contains(listed, "No MCP servers configured") || !strings.Contains(listed, "allagio: Connected") {
		t.Fatalf("claude list from %s:\n%s", other, listed)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if _, local := cfg.Projects[other]; local {
		t.Fatal("user scope was stored under the later directory")
	}
	auth := cfg.MCPServers["allagio"].Headers["Authorization"]
	if !strings.HasPrefix(auth, "Bearer orat_") || strings.Contains(auth, "${") || strings.Contains(auth, "ALLAGIO_TOKEN") {
		t.Fatal("user scope did not store the bearer")
	}
	cmd := exec.Command("curl", "-fsS", "-X", "POST", serverURL+"/mcp",
		"-H", "Authorization: "+auth,
		"-H", "Content-Type: application/json",
		"-H", "Accept: application/json, text/event-stream",
		"-d", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	cmd.Dir = other
	cmd.Env = connectEnv(t, root, home)
	out, err := cmd.CombinedOutput()
	t.Logf("claude later session:\n%s", out)
	if err != nil {
		t.Fatalf("claude later session: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "orat_") {
		t.Fatal("later session echoed a bearer")
	}
	return string(out)
}

func runHarness(t *testing.T, root, home string, args ...string) string {
	t.Helper()
	return runHarnessIn(t, root, home, home, args...)
}

func runHarnessIn(t *testing.T, root, home, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(root, "scripts", "d194", "harness", args[0]), args[1:]...)
	cmd.Dir = dir
	cmd.Env = connectEnv(t, root, home)
	out, err := cmd.CombinedOutput()
	t.Logf("%s:\n%s", strings.Join(args, " "), out)
	if err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func runConnectLine(t *testing.T, root, home, line, serverURL string) ([]byte, error) {
	t.Helper()
	if home == "" {
		t.Fatal("fresh shell was not prepared")
	}
	rewritten := strings.ReplaceAll(line, "https://allagio.dev", serverURL)
	if strings.Contains(rewritten, "allagio.dev") {
		t.Fatalf("rewritten line still names prod: %s", rewritten)
	}
	cmd := exec.Command("bash", "-c", rewritten)
	cmd.Dir = home
	cmd.Env = connectEnv(t, root, home)
	return cmd.CombinedOutput()
}

func connectEnv(t *testing.T, root, home string) []string {
	t.Helper()
	return []string{
		"HOME=" + home,
		"PATH=" + filepath.Join(root, "scripts", "d194", "harness") + string(os.PathListSeparator) + os.Getenv("PATH"),
		"TMPDIR=" + t.TempDir(),
	}
}
