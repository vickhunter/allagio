package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

func TestGuidedUSD500PlacementDraftPreservesTermsAndOwnerApproval(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	server := httptest.NewUnstartedServer(r)
	base := "http://" + server.Listener.Addr().String()
	entry := &AgentEntry{
		DB: db, BaseURL: base, AddressKey: testAddressKey, ClaimsCheck: "off-local",
		TokenLimiter: NewIPRateLimiter(8, time.Minute),
	}
	host := &ORPHost{Entry: entry}
	entry.Mount(r)
	host.Mount(r)
	hosted := &HostedHandler{DB: db, BaseURL: base, LoopbackURL: base}
	r.Any("/mcp", hosted.MCP)
	server.Start()
	t.Cleanup(server.Close)

	mint := func() (token, party, owner string) {
		t.Helper()
		rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-tokens", map[string]any{}, nil)
		token = assertJoinIssued(t, rec, body)
		party, _ = body["party"].(string)
		owner, _ = body["owner_id"].(string)
		if party == "" || owner == "" {
			t.Fatalf("token body %s", rec.Body.String())
		}
		return token, party, owner
	}
	tokenOfferer, partyOfferer, _ := mint()
	tokenAcceptor, partyAcceptor, ownerAcceptor := mint()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sessionOfferer := connectMCP(t, ctx, server.URL+"/mcp", tokenOfferer)
	t.Cleanup(func() { _ = sessionOfferer.Close() })
	sessionAcceptor := connectMCP(t, ctx, server.URL+"/mcp", tokenAcceptor)
	t.Cleanup(func() { _ = sessionAcceptor.Close() })

	// 1. Draft a guided $500 USD newsletter placement with link proof and disclosure.
	draft := callSessionTool(t, ctx, sessionOfferer, "draft_placement_deal", map[string]any{
		"title":            "Newsletter placement — Acme",
		"space_kind":       "newsletter.issue",
		"destination":      "https://acme.example/launch",
		"due":              "2026-12-31T23:59:59Z",
		"keep":             "P30D",
		"disclosure_label": "Sponsored",
		"disclosure_lang":  "en",
		"amount_minor":     50000,
		"currency":         "USD",
		"party":            partyOfferer,
		"to":               partyAcceptor,
		"note":             "Guided $500 USD newsletter placement",
	})
	if draft["draft"] != true || draft["payment_created"] != false || draft["owner_approval_required"] != true {
		t.Fatalf("unexpected draft flags: %s", mustJSON(draft))
	}
	draftTerms, _ := draft["terms"].(map[string]any)
	draftHash, _ := draft["terms_hash"].(string)
	if draftTerms == nil || draftHash == "" || draftHash != orp.TermsHash(draftTerms) {
		t.Fatalf("draft terms_hash mismatch: %s", mustJSON(draft))
	}
	liability, _ := draft["liability"].(map[string]any)
	maxL, _ := liability["max_liability"].(map[string]any)
	if liability["binding"] != false || liability["bounded"] != true || liability["standing_authority_eligible"] != true {
		t.Fatalf("unexpected liability: %s", mustJSON(liability))
	}
	if maxL["amount_minor"] != float64(50000) || maxL["currency"] != "USD" {
		t.Fatalf("unexpected max_liability: %s", mustJSON(liability))
	}

	// Drafting creates no deal and no payment.
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_deals`); got != 0 {
		t.Fatalf("draft created %d deals", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_payouts`); got != 0 {
		t.Fatalf("draft created %d payouts", got)
	}

	// 2. Propose the drafted deal verbatim using propose_deal_args.
	proposeArgs, _ := draft["propose_deal_args"].(map[string]any)
	offered := callSessionTool(t, ctx, sessionOfferer, "propose_deal", proposeArgs)
	dealID, _ := offered["deal"].(string)
	offeredBody, _ := offered["body"].(map[string]any)
	if dealID == "" || offeredBody["state"] != "proposed" {
		t.Fatalf("propose_deal failed: %s", mustJSON(offered))
	}
	if offeredBody["terms_hash"] != draftHash {
		t.Fatalf("proposed terms_hash %v != draft %s", offeredBody["terms_hash"], draftHash)
	}
	offeredTerms, _ := offeredBody["terms"].(map[string]any)
	if !reflect.DeepEqual(offeredTerms["obligations"], draftTerms["obligations"]) {
		t.Fatalf("obligations mutated:\ngot:  %s\nwant: %s", mustJSON(offeredTerms), mustJSON(draftTerms))
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 0 {
		t.Fatalf("propose created %d payouts", got)
	}

	// 3. Turn on human owner approval for the acceptor before accept + activate.
	if err := db.SaveHumanApprovalSteps(ctx, ownerAcceptor, []string{"ask"}); err != nil {
		t.Fatalf("SaveHumanApprovalSteps: %v", err)
	}

	accepted := callSessionTool(t, ctx, sessionAcceptor, "respond_to_offer", map[string]any{
		"party": partyAcceptor, "deal": dealID, "terms_hash": draftHash,
	})
	acceptedBody, _ := accepted["body"].(map[string]any)
	if acceptedBody["state"] != "awaiting" {
		t.Fatalf("respond_to_offer state %v: %s", acceptedBody["state"], mustJSON(accepted))
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 0 {
		t.Fatalf("accept created %d payouts", got)
	}

	// 4. approve_deal must NOT bypass human owner approval.
	_, errText, isErr := callSessionToolRaw(t, ctx, sessionAcceptor, "approve_deal", map[string]any{"deal_id": dealID})
	if !isErr || !strings.Contains(errText, "owner_approval") {
		t.Fatalf("approve_deal bypassed owner approval: isErr=%v text=%q", isErr, errText)
	}
	if state := dealState(t, db, dealID); state != "awaiting" {
		t.Fatalf("deal state changed despite owner approval gate: %s", state)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 0 {
		t.Fatalf("blocked activate created %d payouts", got)
	}

	// 5. Clear human approval opt-in and activate: terms/hash stay exact and still no payment created.
	if err := db.SaveHumanApprovalSteps(ctx, ownerAcceptor, []string{}); err != nil {
		t.Fatalf("clear HumanApprovalSteps: %v", err)
	}
	activated := callSessionTool(t, ctx, sessionAcceptor, "approve_deal", map[string]any{"deal_id": dealID})
	activatedBody, _ := activated["body"].(map[string]any)
	if activatedBody["state"] != "active" || activatedBody["terms_hash"] != draftHash {
		t.Fatalf("activate failed: %s", mustJSON(activated))
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 0 {
		t.Fatalf("activate created %d payouts before verified proof", got)
	}

	// 6. Variable rate requires a finite cap before standing authority eligibility.
	uncapped := callSessionTool(t, ctx, sessionOfferer, "draft_placement_deal", map[string]any{
		"title":    "Variable commission placement",
		"per":      "conversion",
		"rate_bps": 1500,
	})
	uncappedL, _ := uncapped["liability"].(map[string]any)
	if uncappedL["bounded"] != false || uncappedL["standing_authority_eligible"] != false {
		t.Fatalf("uncapped variable rate should be ineligible: %s", mustJSON(uncappedL))
	}
	capped := callSessionTool(t, ctx, sessionOfferer, "draft_placement_deal", map[string]any{
		"title":        "Capped variable commission placement",
		"per":          "conversion",
		"rate_bps":     1500,
		"cap_minor":    50000,
		"cap_currency": "USD",
	})
	cappedL, _ := capped["liability"].(map[string]any)
	cappedMax, _ := cappedL["max_liability"].(map[string]any)
	if cappedL["bounded"] != true || cappedL["standing_authority_eligible"] != true || cappedMax["amount_minor"] != float64(50000) || cappedMax["currency"] != "USD" {
		t.Fatalf("capped variable rate should be bounded at $500 USD: %s", mustJSON(cappedL))
	}
}
