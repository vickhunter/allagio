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

// TestSignedUpPublisherTokenClosesTheDeal is the path an agent actually
// runs: signup with categories, then a token for that same site key. The
// maker finds that party and the publisher's token accepts. Open signup
// returns 429 after OpenSignupPerMinute (8) requests a minute from one
// address, and after 30 in a day. This test stays under that cap.
func TestSignedUpPublisherTokenClosesTheDeal(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	publisherClient := distinctORPClient(r, 2)
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	rec, body := postJSON(t, publisherClient, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Test notes", "email": "d199-token@example.com",
		"domain": "publisher-d199.example", "categories": []string{d199Niche},
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup %d %s", rec.Code, rec.Body.String())
	}
	ownerID, _ := body["owner_id"].(string)
	siteKey, _ := body["api_key"].(string)
	tokenRec, tokenBody := postJSON(t, r, http.MethodPost, "/v1/agent-tokens", map[string]any{}, map[string]string{"X-API-Key": siteKey})
	party, _ := tokenBody["party"].(string)
	access, _ := tokenBody["access_token"].(string)
	if tokenRec.Code != http.StatusCreated || tokenBody["owner_id"] != ownerID || party != orp.MemberParty("127.0.0.1:8080", ownerID) || access == "" {
		t.Fatalf("token %d owner %v party %s", tokenRec.Code, tokenBody["owner_id"], party)
	}
	joinRec, joinBody := postJSON(t, r, http.MethodPost, "/orp/join", map[string]any{}, map[string]string{"X-API-Key": siteKey})
	if joinRec.Code != http.StatusCreated || joinBody["party"] != party || joinBody["token"] == "" || joinBody["token"] == access {
		t.Fatalf("join %d %v", joinRec.Code, joinBody["party"])
	}
	makerToken, maker := joinParty(t, distinctORPClient(r, 1))
	if maker == "" || maker == party {
		t.Fatalf("maker party %s", maker)
	}
	w := &d199World{
		t: t, db: entry.DB, r: r, server: server,
		publisherToken: access, publisher: party, makerToken: makerToken, maker: maker,
	}
	w.matched = w.partyFromFindPartners(d199Niche)
	if w.matched != party {
		t.Fatalf("matched %s", w.matched)
	}
	w.directOfferWithTerms(paidTerms(""))
	w.acceptDeal()
	w.approveDeal()
	var state string
	if err := entry.DB.Pool.QueryRow(context.Background(), `SELECT state FROM orp_deals WHERE id=$1`, w.dealID).Scan(&state); err != nil || state != "active" {
		t.Fatalf("deal %s %v", state, err)
	}
	clickForDeal(t, distinctORPClient(r, 3), w.dealID, makerToken)
	payout := lastPayoutRecord(t, inboxMessages(t, r, access))
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payout["payout"].(string)+"/sent", map[string]any{"ref": "test-ref"}, bearerHeader(makerToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("report sent: %d %s", rec.Code, rec.Body.String())
	}
	confirm := orpEnvelope("payout", "m_d199_confirm", party, map[string]any{"payout": payout["payout"], "answer": "confirm"})
	confirm["deal"] = w.dealID
	rec, body = postJSON(t, r, http.MethodPost, "/orp", confirm, bearerHeader(access))
	if rec.Code != http.StatusOK || body["body"].(map[string]any)["state"] != "paid" {
		t.Fatalf("confirm paid: %d %s", rec.Code, rec.Body.String())
	}
}

// TestUnsetClaimsCheckHidesPendingDiscovery locks the hosted default. An
// empty CLAIMS_CHECK resolves to stub, and waiting spaces stay hidden until
// someone sets ALLAGIO_TEST_DISCOVERY or CLAIMS_CHECK to stub or off-local.
func TestUnsetClaimsCheckHidesPendingDiscovery(t *testing.T) {
	_, r := d199HostGate(t, config.ClaimsStub, true, false)
	rec, _ := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Hidden notes", "email": "d199-hidden@example.com",
		"domain": "hidden-d199.example", "categories": []string{d199Niche},
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup %d %s", rec.Code, rec.Body.String())
	}
	dirRec, dirBody := postJSON(t, r, http.MethodGet, "/v1/directory/publishers", nil, nil)
	if dirRec.Code != http.StatusOK || dirBody["total"] != float64(0) {
		t.Fatalf("unset directory %v", dirBody["total"])
	}
	suggestRec, _ := postJSON(t, r, http.MethodPost, "/orp/suggest", map[string]any{"text": d199Niche, "limit": 5}, nil)
	if suggestRec.Code != http.StatusOK || strings.Contains(suggestRec.Body.String(), d199Niche) {
		t.Fatalf("unset suggest %d %s", suggestRec.Code, suggestRec.Body.String())
	}
	makerToken, maker := joinParty(t, r)
	if items := discoverSpaces(t, r, makerToken, maker, "m_d199_unset"); len(items) != 0 {
		t.Fatalf("unset discover %v", items)
	}
}

func TestPublisherSignupCategoriesAndName(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	entry.PageFetch = func(_ context.Context, rawURL string) (string, bool) {
		if strings.Contains(rawURL, "derived-d199.com") {
			return `<html><head><title>Ignored</title><meta name="keywords" content="notes.writing, News!"></head></html>`, true
		}
		return "", false
	}
	rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "  <b>Notes</b>\u200b ", "email": "d199-derived@example.com",
		"domain": "derived-d199.com",
	}, nil)
	cats, _ := body["categories"].([]any)
	if rec.Code != http.StatusCreated || len(cats) != 3 || cats[0] != "notes.writing" || cats[1] != "news" || cats[2] != "ignored" || body["categories_source"] != categoriesSourcePage {
		t.Fatalf("derived %d %s", rec.Code, rec.Body.String())
	}
	var storedName string
	if err := entry.DB.Pool.QueryRow(context.Background(), `SELECT name FROM owners WHERE id=$1`, body["owner_id"]).Scan(&storedName); err != nil || storedName != "Notes" {
		t.Fatalf("stored name %q %v", storedName, err)
	}
	var topics string
	if err := entry.DB.Pool.QueryRow(context.Background(), `SELECT space->>'title' FROM orp_spaces WHERE owner_id=$1`, body["owner_id"]).Scan(&topics); err != nil || topics != "Notes" {
		t.Fatalf("space title %q %v", topics, err)
	}
	hintRec, hintBody := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "No topics", "email": "d199-hint@example.com",
		"domain": "hint-d199.example",
	}, nil)
	if hintRec.Code != http.StatusCreated || hintBody["categories_hint"] != categoriesHint || hintBody["categories"] != nil {
		t.Fatalf("hint %d %s", hintRec.Code, hintRec.Body.String())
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
		w.makerToken, w.maker = joinParty(t, distinctORPClient(w.r, 1))
		if w.maker == "" || w.maker == w.publisher {
			t.Fatal("the two signups share a party")
		}
	case "And a publisher signs up with a separate keyless join":
		w.publisherToken, w.publisher = joinParty(t, distinctORPClient(w.r, 2))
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
	w.directOfferWithTerms(d199Terms())
}

func (w *d199World) directOfferWithTerms(terms map[string]any) {
	t := w.t
	if w.matched == "" || w.matched == w.maker {
		t.Fatal("directed offer has no matched publisher")
	}
	msg := orpEnvelope("offer", "m_d199_direct", w.maker, map[string]any{"terms": terms})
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
	return d199HostGate(t, claims, false, false)
}

func d199HostGate(t *testing.T, claims string, discoverySet, discoveryOn bool) (*AgentEntry, *gin.Engine) {
	t.Helper()
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{
		DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, TrustedPlatform: testORPTrustedHeader,
		ClaimsCheck: claims, PendingDiscoverySet: discoverySet, PendingDiscovery: discoveryOn,
		TokenLimiter: NewIPRateLimiter(8, time.Minute),
	}
	r := mountORP(entry, &ORPHost{Entry: entry, SuggestLimiter: NewIPRateLimiter(30, time.Minute)})
	hosted := &HostedHandler{DB: db, ClaimsCheck: claims, PendingDiscovery: entry.PendingDiscovery, PendingDiscoverySet: entry.PendingDiscoverySet}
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
	return orpFeatureSteps(t, "d199", "find-each-other.feature", title)
}

func orpFeatureSteps(t *testing.T, directory, feature, title string) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", directory, feature))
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
