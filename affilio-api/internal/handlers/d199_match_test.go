package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/dcp"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	d199Niche = "zqnichepress"
	d199Site  = "zqsitepress"
	d199Offer = "zqtestoffer"
)

func TestMakerAgentFindsANewPublisherByNiche(t *testing.T) {
	runD199Scenario(t, "maker agent finds a new publisher by niche")
}

func TestPublisherAgentFindsAMakerOffer(t *testing.T) {
	runD199Scenario(t, "publisher agent finds a maker offer")
}

// TestPendingStaysHiddenWhenClaimsAreReal locks the live gate. Waiting
// offers and spaces stay out of discover, suggest, and the publisher directory.
func TestPendingStaysHiddenWhenClaimsAreReal(t *testing.T) {
	_, r := d199Host(t, config.ClaimsReal)
	pubToken, publisher := joinParty(t, r)
	makerToken, maker := joinParty(t, r)
	putD199Space(t, r, pubToken, publisher, d199Niche)
	postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d199_real", maker, map[string]any{"terms": d199Terms()}), bearerHeader(makerToken))

	if items := discoverSpaces(t, r, makerToken, maker, "m_d199_realsp"); len(items) != 0 {
		t.Fatalf("real mode listed the waiting space %v", items)
	}
	foundRec, foundBody := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("discover", "m_d199_realof", publisher, map[string]any{
		"want": "offers", "query": d199Offer, "limit": 5,
	}), bearerHeader(pubToken))
	if foundRec.Code != http.StatusOK || foundBody["body"].(map[string]any)["empty_reason"] != "no_match" || strings.Contains(foundRec.Body.String(), d199Offer) {
		t.Fatalf("real mode discover %d %s", foundRec.Code, foundRec.Body.String())
	}
	suggestRec, _ := postJSON(t, r, http.MethodPost, "/orp/suggest", map[string]any{"text": d199Offer, "limit": 5}, nil)
	if suggestRec.Code != http.StatusOK || strings.Contains(suggestRec.Body.String(), d199Offer) || strings.Contains(suggestRec.Body.String(), pendingOwnerApproval) {
		t.Fatalf("real mode suggest %d %s", suggestRec.Code, suggestRec.Body.String())
	}
	dirRec, dirBody := postJSON(t, r, http.MethodGet, "/v1/directory/publishers", nil, nil)
	if dirRec.Code != http.StatusOK || dirBody["total"] != float64(0) {
		t.Fatalf("real mode directory %d %v", dirRec.Code, dirBody["total"])
	}
}

type d199World struct {
	t              *testing.T
	db             *database.DB
	r              http.Handler
	server         *httptest.Server
	publisherToken string
	publisher      string
	makerToken     string
	maker          string
	matched        string
	dealID         string
	termsHash      string
}

func runD199Scenario(t *testing.T, title string) {
	t.Helper()
	steps := d199Steps(t, title)
	entry, r := d199Host(t, config.ClaimsOffLocal)
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	w := &d199World{t: t, db: entry.DB, r: r, server: server}
	for _, step := range steps {
		w.run(step)
	}
}

func (w *d199World) run(step string) {
	t := w.t
	switch step {
	case "Given a test-mode host":
		if w.r == nil || w.db == nil {
			t.Fatal("no host")
		}
	case "And a publisher signs up a test site with categories":
		w.publisherToken, w.publisher = joinParty(t, w.r)
		putD199Space(t, w.r, w.publisherToken, w.publisher, d199Niche)
	case "And a site signup with categories is in the directory":
		w.signupSite(d199Site)
	case "And a maker signs up with a separate keyless join":
		w.makerToken, w.maker = joinParty(t, w.r)
		if w.maker == "" || w.maker == w.publisher {
			t.Fatal("the two signups share a party")
		}
	case "And a publisher signs up with a separate keyless join":
		w.publisherToken, w.publisher = joinParty(t, w.r)
		if w.publisher == "" || w.publisher == w.maker {
			t.Fatal("the two signups share a party")
		}
	case "And the maker publishes a standing TEST offer", "And a maker publishes a standing TEST offer":
		if w.makerToken == "" {
			w.makerToken, w.maker = joinParty(t, w.r)
		}
		rec, body := postJSON(t, w.r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d199_test", w.maker, map[string]any{"terms": d199Terms()}), bearerHeader(w.makerToken))
		inner, _ := body["body"].(map[string]any)
		waiting, _ := inner["waiting"].(map[string]any)
		if rec.Code != http.StatusOK || waiting["step"] != "list" {
			t.Fatalf("standing offer %d", rec.Code)
		}
		var listed bool
		if err := w.db.Pool.QueryRow(context.Background(), `SELECT listed FROM orp_offers WHERE party=$1`, w.maker).Scan(&listed); err != nil || listed {
			t.Fatalf("offer listed before approval %v %v", listed, err)
		}
	case "When the maker searches that niche once":
		w.matched = w.partyFromFindPartners(d199Niche)
		if w.matched == "" || w.matched == w.maker {
			t.Fatalf("maker search returned %q", w.matched)
		}
	case "When the publisher searches for that offer once":
		w.matched = w.partyFromFindPartners(d199Offer)
		if w.matched != w.maker {
			t.Fatalf("publisher search returned %q", w.matched)
		}
	case "Then find_partners returns the publisher":
		if w.matched != w.publisher {
			t.Fatalf("find_partners party %s", w.matched)
		}
	case "And discover want=spaces returns the publisher":
		if got := w.spaceParty(w.makerToken, w.maker, d199Niche); got != w.publisher {
			t.Fatalf("discover spaces %s", got)
		}
	case "And suggest returns the publisher":
		if got := partyIn(w.suggest(d199Niche), d199Niche); got != w.publisher {
			t.Fatalf("suggest publisher %s", got)
		}
	case "And the publisher directory returns the publisher":
		if !w.directoryHas(w.publisher, d199Niche) {
			t.Fatal("directory missed the publisher")
		}
	case "Then find_partners returns the offer labelled pending owner approval",
		"And discover returns the offer labelled pending owner approval",
		"And suggest returns the offer labelled pending owner approval":
		w.expectPendingOffer(step)
	case "When the maker sends a directed offer to the matched party":
		w.directOffer()
	case "And the publisher accepts":
		w.acceptDeal()
	case "And the publisher approves the deal":
		w.approveDeal()
	case "Then the deal is active":
		var state string
		if err := w.db.Pool.QueryRow(context.Background(), `SELECT state FROM orp_deals WHERE id=$1`, w.dealID).Scan(&state); err != nil || state != "active" {
			t.Fatalf("deal %s %v", state, err)
		}
	default:
		t.Fatalf("step is not executable: %q", step)
	}
}

func (w *d199World) signupSite(category string) {
	t := w.t
	rec, body := postJSON(t, w.r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Test notes", "email": "d199-publisher@example.com",
		"domain": "publisher-d199.example", "categories": []string{category},
	}, nil)
	if rec.Code != http.StatusCreated || body["error"] != nil {
		t.Fatalf("site signup %d %v", rec.Code, body["error"])
	}
	if !w.directoryHas("", category) {
		t.Fatal("directory missed the signed-up site")
	}
	if partyIn(w.suggest(category), category) == "" {
		t.Fatal("suggest missed the signed-up site")
	}
	if !strings.Contains(d199JSON(w.findPartners(category)), category) {
		t.Fatal("find_partners missed the signed-up site")
	}
	items := discoverSpaces(t, w.r, w.publisherToken, w.publisher, "m_d199_site")
	if partyIn(items, category) == "" || strings.Contains(d199JSON(items), "locator") {
		t.Fatal("discover missed the signed-up site")
	}
}

func (w *d199World) partyFromFindPartners(text string) string {
	t := w.t
	body := w.findPartners(text)
	if err := orp.ValidateAgainst(filepath.Join(orpRepoRoot(t), "docs", "protocol", "schema", "0.4", "http", "suggest-response.schema.json"), body); err != nil {
		t.Fatalf("find_partners schema %v", err)
	}
	return partyIn(body["items"], text)
}

func (w *d199World) findPartners(text string) map[string]any {
	w.t.Helper()
	out, err := dcp.CallTool(dcp.NewClient(w.server.URL, ""), "find_partners", map[string]interface{}{"text": text, "limit": json.Number("5")})
	if err != nil {
		w.t.Fatalf("find_partners %v", err)
	}
	return out
}

func (w *d199World) suggest(text string) []any {
	w.t.Helper()
	rec, body := postJSON(w.t, w.r, http.MethodPost, "/orp/suggest", map[string]any{"text": text, "limit": 5}, nil)
	if rec.Code != http.StatusOK {
		w.t.Fatalf("suggest %d", rec.Code)
	}
	items, _ := body["items"].([]any)
	return items
}

func (w *d199World) spaceParty(token, from, text string) string {
	w.t.Helper()
	rec, body := postJSON(w.t, w.r, http.MethodPost, "/orp", orpEnvelope("discover", "m_d199_spaces", from, map[string]any{
		"want": "spaces", "query": text, "limit": 5,
	}), bearerHeader(token))
	if rec.Code != http.StatusOK {
		w.t.Fatalf("discover %d", rec.Code)
	}
	if err := orp.ValidateAgainst(filepath.Join(orpRepoRoot(w.t), "docs", "protocol", "schema", "0.3", "messages", "results.schema.json"), body); err != nil {
		w.t.Fatalf("discover schema %v", err)
	}
	inner, _ := body["body"].(map[string]any)
	return partyIn(inner["items"], text)
}

func (w *d199World) directoryHas(party, category string) bool {
	w.t.Helper()
	rec, body := postJSON(w.t, w.r, http.MethodGet, "/v1/directory/publishers", nil, nil)
	if rec.Code != http.StatusOK {
		w.t.Fatalf("directory %d", rec.Code)
	}
	items, _ := body["items"].([]any)
	raw := d199JSON(body)
	if int(body["total"].(float64)) != len(items) || strings.Contains(raw, "locator") || strings.Contains(raw, "@") {
		w.t.Fatalf("directory shape")
	}
	for _, itemRaw := range items {
		item, _ := itemRaw.(map[string]any)
		if party != "" && item["party"] != party {
			continue
		}
		if category != "" && !strings.Contains(d199JSON(item), category) {
			continue
		}
		if item["approval"] != pendingOwnerApproval {
			continue
		}
		return true
	}
	return false
}

func (w *d199World) expectPendingOffer(step string) {
	t := w.t
	var items []any
	acceptID := "m_d199_acc1"
	switch {
	case strings.HasPrefix(step, "Then find_partners"):
		items, _ = w.findPartners(d199Offer)["items"].([]any)
	case strings.Contains(step, "discover"):
		acceptID = "m_d199_acc2"
		rec, body := postJSON(t, w.r, http.MethodPost, "/orp", orpEnvelope("discover", "m_d199_pfind", w.publisher, map[string]any{
			"want": "offers", "query": d199Offer, "limit": 5,
		}), bearerHeader(w.publisherToken))
		if rec.Code != http.StatusOK {
			t.Fatalf("discover offer %d", rec.Code)
		}
		inner, _ := body["body"].(map[string]any)
		items, _ = inner["items"].([]any)
	default:
		acceptID = "m_d199_acc3"
		items = w.suggest(d199Offer)
	}
	raw := d199JSON(items)
	if !strings.Contains(raw, d199Offer) || !strings.Contains(raw, pendingOwnerApproval) || !strings.Contains(raw, w.maker) {
		t.Fatalf("%s missed the pending offer", step)
	}
	accept, acceptBody := postJSON(t, w.r, http.MethodPost, "/orp", orpEnvelope("accept", acceptID, w.publisher, map[string]any{
		"offer": offerIDFrom(items), "terms_hash": "sha256-" + strings.Repeat("a", 43),
	}), bearerHeader(w.publisherToken))
	if accept.Code != http.StatusNotFound || acceptBody["body"].(map[string]any)["code"] != "not_found" {
		t.Fatalf("pending accept %d", accept.Code)
	}
}

func (w *d199World) directOffer() {
	t := w.t
	if w.matched == "" || w.matched == w.maker {
		t.Fatal("directed offer has no matched publisher")
	}
	msg := orpEnvelope("offer", "m_d199_direct", w.maker, map[string]any{"terms": d199Terms()})
	msg["to"] = w.matched
	rec, body := postJSON(t, w.r, http.MethodPost, "/orp", msg, bearerHeader(w.makerToken))
	inner, _ := body["body"].(map[string]any)
	w.dealID, _ = body["deal"].(string)
	w.termsHash, _ = inner["terms_hash"].(string)
	if rec.Code != http.StatusOK || inner["state"] != "proposed" || w.dealID == "" || w.matched != w.publisher {
		t.Fatalf("directed offer %d state %v", rec.Code, inner["state"])
	}
}

func (w *d199World) acceptDeal() {
	t := w.t
	msg := orpEnvelope("accept", "m_d199_accept", w.publisher, map[string]any{"terms_hash": w.termsHash})
	msg["deal"] = w.dealID
	rec, body := postJSON(t, w.r, http.MethodPost, "/orp", msg, bearerHeader(w.publisherToken))
	inner, _ := body["body"].(map[string]any)
	if rec.Code != http.StatusOK || inner["state"] != "awaiting" {
		t.Fatalf("accept %d state %v", rec.Code, inner["state"])
	}
}

func (w *d199World) approveDeal() {
	t := w.t
	rec, body := postJSON(t, w.r, http.MethodPost, "/orp/deals/"+w.dealID+"/activate", nil, bearerHeader(w.publisherToken))
	inner, _ := body["body"].(map[string]any)
	if rec.Code != http.StatusOK || inner["state"] != "active" {
		t.Fatalf("approve %d state %v", rec.Code, inner["state"])
	}
}

func d199Host(t *testing.T, claims string) (*AgentEntry, *gin.Engine) {
	t.Helper()
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{
		DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey,
		ClaimsCheck: claims, TokenLimiter: NewIPRateLimiter(8, time.Minute),
	}
	r := mountORP(entry, &ORPHost{Entry: entry, SuggestLimiter: NewIPRateLimiter(30, time.Minute)})
	hosted := &HostedHandler{DB: db, ClaimsCheck: claims}
	r.GET("/v1/directory/publishers", hosted.DirectoryPublishers)
	return entry, r
}

func putD199Space(t *testing.T, r http.Handler, token, from, category string) {
	t.Helper()
	msg := orpEnvelope("space", "m_d199_put", from, map[string]any{
		"action": "put",
		"space": map[string]any{
			"id": "sp_d199_site", "kind": "web.page", "platform": "web",
			"title": "Test notes", "topics": []any{category},
			"locator": "https://publisher-d199.example/",
		},
	})
	rec, body := postJSON(t, r, http.MethodPost, "/orp", msg, bearerHeader(token))
	inner, _ := body["body"].(map[string]any)
	if rec.Code != http.StatusOK || inner["status"] != "waiting" {
		t.Fatalf("space %d", rec.Code)
	}
}

func d199Terms() map[string]any {
	terms := testTerms()
	terms["title"] = "TEST " + d199Offer
	return terms
}

func partyIn(items any, text string) string {
	list, _ := items.([]any)
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		if strings.Contains(d199JSON(item), text) {
			party, _ := item["party"].(string)
			return party
		}
	}
	return ""
}

func offerIDFrom(items []any) string {
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		offer, _ := item["offer"].(map[string]any)
		if id, _ := offer["id"].(string); id != "" {
			return id
		}
	}
	return ""
}

func d199JSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func d199Steps(t *testing.T, title string) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "d199", "find-each-other.feature"))
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	inScenario := false
	for _, line := range strings.Split(string(body), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "Scenario:") {
			inScenario = strings.TrimSpace(strings.TrimPrefix(trim, "Scenario:")) == title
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
		t.Fatalf("scenario %q has no steps", title)
	}
	return steps
}
