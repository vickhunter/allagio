package handlers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMCPToolTableMatchesLLMSFullTools(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "mcp.md"))
	if err != nil {
		t.Fatal(err)
	}
	table := sectionAfter(string(doc), "## Tool reference")
	if table == "" {
		t.Fatal("docs/mcp.md has no Tool reference section")
	}
	row := regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| (.+) \\|$")
	var tableNames []string
	purposes := map[string]string{}
	for _, m := range row.FindAllStringSubmatch(table, -1) {
		tableNames = append(tableNames, m[1])
		purposes[m[1]] = m[2]
	}

	tools := sectionAfter(llmsFullDocument(), "## Tools")
	bullet := regexp.MustCompile(`(?m)^- ([a-z_]+): (.+)$`)
	var llmsNames []string
	for _, m := range bullet.FindAllStringSubmatch(tools, -1) {
		llmsNames = append(llmsNames, m[1])
		if strings.HasPrefix(m[2], "Coming soon.") && !strings.HasPrefix(purposes[m[1]], "Coming soon.") {
			t.Errorf("%s is coming soon in llms-full.txt but not in docs/mcp.md", m[1])
		}
	}
	if len(llmsNames) == 0 {
		t.Fatal("llms-full.txt has no Tools section")
	}
	if strings.Join(tableNames, ",") != strings.Join(llmsNames, ",") {
		t.Fatalf("docs/mcp.md tool table drifted from llms-full.txt Tools\ntable: %v\nllms:  %v", tableNames, llmsNames)
	}
}

func sectionAfter(text, heading string) string {
	at := strings.Index(text, "\n"+heading+"\n")
	if at < 0 {
		return ""
	}
	rest := text[at+len(heading)+2:]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}
