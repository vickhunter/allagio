package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/orp"
)

func TestD212AgentGivenOnlyDocsFindsApprovalLink(t *testing.T) {
	for _, doc := range d212AgentDocs() {
		t.Run(doc.name, func(t *testing.T) {
			for _, phrase := range []string{
				"owner_approval_url", "dev.allagio.owner-approval",
				"show this link to the owner", "poll once", "dispute withdraw", "14 days",
				"Set orp to the deal's ORP version", "No dispute ID is needed",
			} {
				if !strings.Contains(doc.body, phrase) {
					t.Errorf("missing %q", phrase)
				}
			}
		})
	}
}

func TestD212DocumentedDisputeWithdraw(t *testing.T) {
	section := d212DocSection(t, llmsFullDocument(), "ORP owner approval and dispute exit")
	example := regexp.MustCompile(`(?m)^ {4}(\{.+\})$`).FindStringSubmatch(section)
	if len(example) != 2 {
		t.Fatal("missing documented dispute withdraw envelope")
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(example[1]), &envelope); err != nil {
		t.Fatalf("decode documented envelope: %v", err)
	}

	entry, r := trustHost(t)
	openerToken, opener := joinParty(t, r)
	respondentToken, respondent := joinParty(t, r)
	setPlacementPublish(t, entry.DB, ownerOfParty(opener), "auto")
	dealID, termsHash := directedDeal(t, r, openerToken, opener, respondent)
	activateDeal(t, entry.DB, r, respondentToken, respondent, dealID, termsHash)
	openDispute(t, r, openerToken, opener, dealID, "m_d212_doc_open")

	host, _, ok := orp.SplitParty(opener)
	if !ok {
		t.Fatalf("invalid opener party %q", opener)
	}
	envelope["to"], envelope["deal"] = orp.HostParty(host), dealID
	send := func(token, party, messageID string) (int, map[string]any) {
		envelope["from"], envelope["id"] = party, messageID
		envelope["ts"] = time.Now().UTC().Format(time.RFC3339)
		rec, reply := postJSON(t, r, http.MethodPost, "/orp", envelope, bearerHeader(token))
		return rec.Code, reply
	}
	checkState := func(want string) {
		t.Helper()
		rec, reply := postJSON(t, r, http.MethodGet, "/orp/deals/"+dealID, nil, bearerHeader(openerToken))
		if rec.Code != http.StatusOK || docBody(t, reply)["state"] != want {
			t.Fatalf("deal read: want %s, got %d %v", want, rec.Code, reply)
		}
	}

	status, reply := send(respondentToken, respondent, "m_d212_doc_respondent")
	if status != http.StatusForbidden || orpMessage(reply) != "Only the opener may withdraw." {
		t.Fatalf("non-opener withdraw: %d %v", status, reply)
	}
	checkState("disputed")

	status, reply = send(openerToken, opener, "m_d212_doc_opener")
	if status != http.StatusOK || docBody(t, reply)["state"] != "active" {
		t.Fatalf("opener withdraw: %d %v", status, reply)
	}
	checkState("active")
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
