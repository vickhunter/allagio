package handlers

import (
	"regexp"
	"strings"
	"testing"
)

func TestD212AgentGivenOnlyDocsFindsApprovalLink(t *testing.T) {
	for _, doc := range d212AgentDocs() {
		t.Run(doc.name, func(t *testing.T) {
			for _, phrase := range []string{
				"owner_approval_url", "dev.allagio.owner-approval",
				"show this link to the owner", "poll once", "dispute withdraw", "14 days",
			} {
				if !strings.Contains(doc.body, phrase) {
					t.Errorf("missing %q", phrase)
				}
			}
		})
	}
}

func TestD212AgentDocRoutesExist(t *testing.T) {
	entry := &AgentEntry{}
	r := mountORP(entry, &ORPHost{Entry: entry})
	(&HostedHandler{}).Mount(r)
	parameter := regexp.MustCompile(`<[^>]+>|\{[^}]+\}|:[\w-]+`)
	normalize := func(path string) string {
		return parameter.ReplaceAllString(path, ":param")
	}
	registered := make(map[string]bool)
	for _, route := range r.Routes() {
		registered[route.Method+" "+normalize(route.Path)] = true
	}
	routeRef := regexp.MustCompile(`\b(GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS)\s+(?:\{\{PUBLIC_BASE_URL\}\})?(/[\w./{}<>:-]*)`)
	check := func(t *testing.T, body string) {
		t.Helper()
		routes := routeRef.FindAllStringSubmatch(body, -1)
		if len(routes) == 0 {
			t.Fatal("no documented routes to check")
		}
		for _, route := range routes {
			path := strings.TrimRight(route[2], ".")
			if !registered[route[1]+" "+normalize(path)] {
				t.Errorf("documented route not registered: %s %s", route[1], path)
			}
		}
	}

	for _, doc := range d212AgentDocs() {
		t.Run(doc.name, func(t *testing.T) {
			check(t, d212DocSection(t, doc.body, "ORP owner approval and dispute exit"))
		})
	}
	for _, heading := range []string{"ORP 0-3 test deal", "ORP 0-4 many-party deal", "ORP 0.4 for a cold agent"} {
		t.Run(heading, func(t *testing.T) {
			check(t, d212DocSection(t, llmsFullDocument(), heading))
		})
	}
}

func d212AgentDocs() []struct{ name, body string } {
	return []struct{ name, body string }{
		{"llms.txt", llmsBody()},
		{"llms-full.txt", llmsFullDocument()},
		{"skill.md", skillMD},
	}
}

func d212DocSection(t *testing.T, doc, heading string) string {
	t.Helper()
	_, rest, ok := strings.Cut("\n"+doc, "\n## "+heading+"\n")
	if !ok {
		t.Fatalf("missing section %q", heading)
	}
	body, _, _ := strings.Cut(rest, "\n## ")
	return body
}
