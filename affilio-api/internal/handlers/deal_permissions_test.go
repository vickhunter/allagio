package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

type permissionFixture struct {
	*orp04Env
	db               *database.DB
	hosted           *HostedHandler
	owners           http.Handler
	payer, publisher party04
	cookies          map[string]*http.Cookie
	csrf             map[string]string
}

func setupPermissions(t *testing.T) *permissionFixture {
	t.Helper()
	db, host, r, cleanup := newORP04(t)
	t.Cleanup(cleanup)
	hosted := &HostedHandler{DB: db, BaseURL: host.Entry.BaseURL}
	owners := gin.New()
	hosted.Mount(owners)
	hosted.Deals = host
	f := &permissionFixture{
		orp04Env: &orp04Env{t: t, r: r}, db: db, hosted: hosted, owners: owners,
		payer: joinDefault(t, r), publisher: joinAuto(t, db, r),
		cookies: map[string]*http.Cookie{}, csrf: map[string]string{},
	}
	for _, owner := range []string{f.payer.owner, f.publisher.owner} {
		f.cookies[owner], f.csrf[owner] = sessionForOwner(t, db, owner, host.Entry.BaseURL)
	}
	claimOwner(t, db, f.payer.owner)
	return f
}

func (f *permissionFixture) owner(p party04, method, path string, payload any) (int, map[string]any) {
	f.t.Helper()
	rec := ownerJSON(f.t, f.hosted, f.owners, f.cookies[p.owner], f.csrf[p.owner], method, "/owner/api"+path, payload)
	body, _ := decodeObject(rec.Body.Bytes())
	return rec.Code, body
}

func (f *permissionFixture) permit(p party04, payload map[string]any) {
	f.t.Helper()
	if code, body := f.owner(p, http.MethodPut, "/permissions", payload); code != http.StatusOK {
		f.t.Fatalf("save permissions: %d %v", code, body)
	}
}

func (f *permissionFixture) approvals(p party04) []map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/approvals", nil)
	if code != http.StatusOK {
		f.t.Fatalf("approvals: %d %v", code, body)
	}
	var out []map[string]any
	for _, item := range body["approvals"].([]any) {
		out = append(out, item.(map[string]any))
	}
	return out
}

func (f *permissionFixture) onlyApproval(p party04) map[string]any {
	f.t.Helper()
	items := f.approvals(p)
	if len(items) != 1 {
		f.t.Fatalf("want one approval, got %v", items)
	}
	return items[0]
}

func usd(amount int64) map[string]any {
	return map[string]any{"amount_minor": amount, "currency": "USD"}
}

func paidMention(amount int64) map[string]any {
	terms := paidTerms("")
	pay := terms["obligations"].([]any)[1].(map[string]any)
	pay["amount"] = usd(amount)
	return terms
}

func (f *permissionFixture) propose(terms map[string]any) (int, map[string]any) {
	f.t.Helper()
	f.n++
	offer := orpEnvelope("offer", "m_perm_offer_"+itoa(f.n), f.payer.party, map[string]any{"terms": terms})
	offer["to"], offer["ts"] = f.publisher.party, f.stamp().Format(time.RFC3339)
	rec, body := postJSON(f.t, f.r, http.MethodPost, "/orp", offer, bearerHeader(f.payer.token))
	return rec.Code, body
}

func (f *permissionFixture) accept(deal, hash string) map[string]any {
	f.t.Helper()
	code, body := f.send(f.publisher, "0.3", "accept", deal, map[string]any{"terms_hash": hash})
	if code != http.StatusOK {
		f.t.Fatalf("accept: %d %v", code, body)
	}
	return docBody(f.t, body)
}

func (f *permissionFixture) agreed(amount int64) (id string, deal map[string]any) {
	f.t.Helper()
	code, body := f.propose(paidMention(amount))
	if code != http.StatusOK {
		f.t.Fatalf("propose: %d %v", code, body)
	}
	id, _ = body["deal"].(string)
	hash, _ := docBody(f.t, body)["terms_hash"].(string)
	return id, f.accept(id, hash)
}

func (f *permissionFixture) activate(p party04, id string) int {
	f.t.Helper()
	rec, _ := postJSON(f.t, f.r, http.MethodPost, "/orp/deals/"+id+"/activate", nil, bearerHeader(p.token))
	return rec.Code
}

func (f *permissionFixture) inboxText(p party04) string {
	f.t.Helper()
	return mustJSON(map[string]any{"messages": inboxMessages(f.t, f.r, p.token)})
}

func TestPayerProposalWaitsForThePayersOwner(t *testing.T) {
	f := setupPermissions(t)
	id, _ := f.agreed(1500)
	for _, agent := range []party04{f.payer, f.publisher} {
		if code := f.activate(agent, id); code != http.StatusForbidden {
			t.Fatalf("agent started a paid deal: %d", code)
		}
	}
	if items := f.approvals(f.publisher); len(items) != 0 {
		t.Fatalf("publisher was asked for the payer: %v", items)
	}
	item := f.onlyApproval(f.payer)
	if item["kind"] != "deal" || item["deal_id"] != id || !slices.Contains(item["reasons"].([]any), any("step_ask")) || !slices.Contains(item["reasons"].([]any), any("over_budget")) {
		t.Fatalf("approval: %v", item)
	}
	path := "/approvals/" + item["id"].(string)
	if code, _ := f.owner(f.publisher, http.MethodPost, path+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusNotFound {
		t.Fatalf("another owner approved: %d", code)
	}
	if code, _ := f.owner(f.payer, http.MethodPost, path+"/approve", map[string]any{"terms_hash": "sha256-other"}); code != http.StatusConflict {
		t.Fatalf("approved unseen terms: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, path+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("approve: %d %v", code, body)
	}
	if items := f.approvals(f.payer); len(items) != 0 {
		t.Fatalf("still asking: %v", items)
	}
}

func TestDealLimitsDecideWhenToAsk(t *testing.T) {
	f := setupPermissions(t)
	for _, tc := range []struct {
		name            string
		payer, receiver map[string]any
		waitsFor        *party04
		reason          string
	}{
		{"within every limit", map[string]any{"max_per_deal": usd(2000), "max_per_month": usd(90000), "ask_above": usd(1500)}, nil, nil, ""},
		{"no budget", map[string]any{}, nil, &f.payer, "over_budget"},
		{"over the deal limit", map[string]any{"max_per_deal": usd(1499)}, nil, &f.payer, "over_budget"},
		{"another currency", map[string]any{"max_per_deal": map[string]any{"amount_minor": 9999, "currency": "EUR"}}, nil, &f.payer, "over_budget"},
		{"above the ask amount", map[string]any{"max_per_deal": usd(2000), "ask_above": usd(1000)}, nil, &f.payer, "over_threshold"},
		{"below the lowest price", map[string]any{"max_per_deal": usd(2000)}, map[string]any{"min_price": usd(1501)}, &f.publisher, "over_threshold"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, side := range []struct {
				party  party04
				limits map[string]any
			}{{f.payer, tc.payer}, {f.publisher, tc.receiver}} {
				payload := map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": nil, "max_per_month": nil, "ask_above": nil, "min_price": nil}
				for key, value := range side.limits {
					payload[key] = value
				}
				f.permit(side.party, payload)
			}
			id, deal := f.agreed(1500)
			if tc.waitsFor == nil {
				if code := f.activate(f.publisher, id); code != http.StatusOK {
					t.Fatalf("agents could not start an allowed deal: %d", code)
				}
				return
			}
			waiting, _ := deal["waiting"].(map[string]any)
			if waiting["party"] != tc.waitsFor.party || f.activate(f.payer, id) != http.StatusForbidden || f.activate(f.publisher, id) != http.StatusForbidden {
				t.Fatalf("waiting: %v", waiting)
			}
			if item := f.onlyApproval(*tc.waitsFor); !slices.Contains(item["reasons"].([]any), any(tc.reason)) {
				t.Fatalf("reasons: %v", item["reasons"])
			} else if code, body := f.owner(*tc.waitsFor, http.MethodPost, "/approvals/"+item["id"].(string)+"/decline", nil); code != http.StatusOK || dealState(t, f.db, id) != "declined" {
				t.Fatalf("decline: %d %v %s", code, body, dealState(t, f.db, id))
			}
		})
	}
}

func TestMonthlyLimitHoldsAcrossConcurrentDeals(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_month": usd(2000)})
	ids := make([]string, 3)
	for i := range ids {
		ids[i], _ = f.agreed(1500)
	}
	codes := make([]int, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.activate(f.payer, id)
		}()
	}
	wg.Wait()
	started := 0
	for _, id := range ids {
		if dealState(t, f.db, id) == "active" {
			started++
		}
	}
	if started != 1 {
		t.Fatalf("%d deals started within a limit for one: %v", started, codes)
	}
	for _, id := range ids {
		if dealState(t, f.db, id) == "awaiting" && f.activate(f.payer, id) != http.StatusForbidden {
			t.Fatal("a used-up month did not ask")
		}
	}
	items := f.approvals(f.payer)
	if len(items) != 2 {
		t.Fatalf("approvals: %v", items)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+items[0]["id"].(string)+"/approve", map[string]any{"terms_hash": items[0]["terms_hash"]}); code != http.StatusOK {
		t.Fatalf("a person could not go over the month: %d %v", code, body)
	}
}

func TestHeldProposalIsSentOnlyByItsOwner(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "ask"}})

	if code, body := f.propose(paidMention(1500)); code != http.StatusForbidden || body["reason"] != "owner_approval" {
		t.Fatalf("proposal was not held: %d %v", code, body)
	}
	if text := f.inboxText(f.publisher); strings.Contains(text, "zqtestmention") {
		t.Fatalf("the other party saw a held proposal: %s", text)
	}
	item := f.onlyApproval(f.payer)
	if item["kind"] != "proposal" || item["counterparty"] != f.publisher.party {
		t.Fatalf("held item: %v", item)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK {
		t.Fatalf("send: %d %v", code, body)
	}
	var id, hash string
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT id, terms_hash FROM orp_deals WHERE state='proposed'`).Scan(&id, &hash); err != nil {
		t.Fatal(err)
	}
	f.accept(id, hash)
	if code := f.activate(f.publisher, id); code != http.StatusOK {
		t.Fatalf("the owner was asked twice for the same terms: %d", code)
	}

	for _, answer := range []struct{ action, note string }{{"decline", "The owner did not send this proposal."}, {"change", "Offer ten instead"}} {
		if code, _ := f.propose(paidMention(1600)); code != http.StatusForbidden {
			t.Fatalf("not held: %d", code)
		}
		item := f.onlyApproval(f.payer)
		if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/"+answer.action, map[string]any{"note": answer.note}); code != http.StatusOK {
			t.Fatalf("%s: %d %v", answer.action, code, body)
		}
		if !strings.Contains(f.inboxText(f.payer), answer.note) || strings.Contains(f.inboxText(f.publisher), answer.note) {
			t.Fatalf("%s note went to the wrong agent", answer.action)
		}
	}
	if countRows(t, f.db, `SELECT COUNT(*) FROM orp_deals`) != 1 {
		t.Fatal("a refused proposal opened a deal")
	}
}

func TestOwnerAsksForDifferentTerms(t *testing.T) {
	f := setupPermissions(t)
	id, _ := f.agreed(1500)
	item := f.onlyApproval(f.payer)
	path := "/approvals/" + item["id"].(string) + "/change"
	if code, _ := f.owner(f.payer, http.MethodPost, path, map[string]any{"note": " "}); code != http.StatusBadRequest {
		t.Fatalf("empty note: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, path, map[string]any{"note": "Too expensive"}); code != http.StatusOK || dealState(t, f.db, id) != "proposed" {
		t.Fatalf("change: %d %v", code, body)
	}
	if strings.Contains(f.inboxText(f.publisher), "Too expensive") {
		t.Fatal("the private note reached the other party")
	}
	code, body := f.send(f.payer, "0.3", "counter", id, map[string]any{"terms": paidMention(900)})
	if code != http.StatusOK {
		t.Fatalf("the agent could not counter: %d %v", code, body)
	}
}

func TestAgentChoiceBeatsTheGeneralOne(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "ask"}})
	_, view := f.owner(f.payer, http.MethodGet, "/permissions", nil)
	agents := view["agents"].([]any)
	if len(agents) != 1 {
		t.Fatalf("agents: %v", agents)
	}
	path := "/agents/" + agents[0].(map[string]any)["id"].(string) + "/permissions"
	if code, _ := f.owner(f.publisher, http.MethodGet, path, nil); code != http.StatusNotFound {
		t.Fatalf("another owner read the agent: %d", code)
	}
	code, body := f.owner(f.payer, http.MethodPut, path, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": usd(1500)})
	if code != http.StatusOK || body["effective"].(map[string]any)["steps"].(map[string]any)["accept"] != "auto" {
		t.Fatalf("agent choice: %d %v", code, body)
	}
	id, _ := f.agreed(1500)
	if code := f.activate(f.payer, id); code != http.StatusOK {
		t.Fatalf("agent choice did not apply: %d", code)
	}
	f.permit(f.payer, map[string]any{"max_per_deal": usd(1500)})
	if code, body = f.owner(f.payer, http.MethodPut, path, map[string]any{"max_per_deal": nil, "ask_above": usd(5000)}); code != http.StatusOK || body["effective"].(map[string]any)["max_per_deal"] == nil {
		t.Fatalf("one agent limit removed the general ones: %d %v", code, body)
	}
	over, _ := f.agreed(1501)
	if code := f.activate(f.payer, over); code != http.StatusForbidden {
		t.Fatalf("the general limit did not hold: %d", code)
	}
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "off"}})
	if code, _ := f.owner(f.payer, http.MethodPut, path, map[string]any{"steps": map[string]any{"propose": "auto"}}); code != http.StatusOK {
		t.Fatalf("save: %d", code)
	}
	if code, body := f.propose(paidMention(1500)); code != http.StatusForbidden || docBody(t, body)["code"] != "step_off" {
		t.Fatalf("off did not win: %d %v", code, body)
	}
}

func TestPausedAgentsCanOnlyStop(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": usd(1500)})
	running, _ := f.agreed(1500)
	if code := f.activate(f.payer, running); code != http.StatusOK {
		t.Fatalf("activate: %d", code)
	}
	open, _ := f.agreed(1500)
	if code, body := f.owner(f.payer, http.MethodPut, "/permissions/paused", map[string]any{"paused": true}); code != http.StatusOK || body["paused"] != true {
		t.Fatalf("pause: %d %v", code, body)
	}
	if code, _ := f.propose(paidMention(1500)); code != http.StatusForbidden {
		t.Fatalf("a paused agent proposed: %d", code)
	}
	if modes, err := f.db.AgentStepModes(context.Background(), f.payer.owner, "", ""); err != nil || modes.OfferMatch != database.ModeOff || modes.Revoke == database.ModeOff {
		t.Fatalf("the pause does not reach the other routes: %+v %v", modes, err)
	}
	for _, agent := range []party04{f.payer, f.publisher} {
		if code := f.activate(agent, open); code != http.StatusForbidden {
			t.Fatalf("a deal started while paused: %d", code)
		}
	}
	if code, body := f.send(f.payer, "0.3", "revoke", running, map[string]any{"scope": "deal", "reason": "owner_request"}); code != http.StatusOK || dealState(t, f.db, running) != "revoked" {
		t.Fatalf("a paused agent could not stop: %d %v", code, body)
	}
	if code, body := f.owner(f.payer, http.MethodPut, "/permissions/paused", map[string]any{"paused": false}); code != http.StatusOK || body["general"].(map[string]any)["steps"].(map[string]any)["accept"] != "auto" {
		t.Fatalf("pause lost the choices: %d %v", code, body)
	}
}

func TestPermissionPatchRefusesBadValues(t *testing.T) {
	f := setupPermissions(t)
	for _, payload := range []map[string]any{
		{},
		{"steps": map[string]any{"accept": "sometimes"}},
		{"steps": map[string]any{"unknown": "ask"}},
		{"steps": map[string]any{"accept": nil}},
		{"max_per_deal": usd(-1)},
		{"max_per_deal": map[string]any{"amount_minor": 1, "currency": "usd"}},
		{"max_per_deal": usd(1), "ask_above": map[string]any{"amount_minor": 1, "currency": "EUR"}},
		{"budget": usd(1)},
	} {
		if code, body := f.owner(f.payer, http.MethodPut, "/permissions", payload); code != http.StatusBadRequest {
			t.Fatalf("%v: %d %v", payload, code, body)
		}
	}
	rec := ownerJSON(t, f.hosted, f.owners, f.cookies[f.payer.owner], "", http.MethodPut, "/owner/api/permissions", map[string]any{"steps": map[string]any{"accept": "auto"}})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("no csrf: %d", rec.Code)
	}
	rec = ownerJSON(t, f.hosted, f.owners, nil, "", http.MethodPut, "/owner/api/permissions", map[string]any{"paused": false})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestOwnerLinksLeadThroughSignIn(t *testing.T) {
	f := setupPermissions(t)
	f.agreed(1500)
	path := "/orp/approve/" + f.onlyApproval(f.payer)["id"].(string)
	rec, _ := postJSON(t, f.r, http.MethodGet, path, nil, map[string]string{"Accept": "text/html,*/*"})
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/auth/login?return_to="+url.QueryEscape(path) {
		t.Fatalf("browser visit: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, allowed := range []string{path, "/claim/Ab_c-9"} {
		if _, ok := loginReturnPathAllowed(allowed); !ok {
			t.Fatalf("sign-in cannot return to %s", allowed)
		}
	}
	for _, refused := range []string{"/claim/", "/claim/a/b", "/orp/approve/../../x", "//evil.example/claim/a"} {
		if _, ok := loginReturnPathAllowed(refused); ok {
			t.Fatalf("sign-in returns to %s", refused)
		}
	}
}

func TestOwnerApprovesInBrowser(t *testing.T) {
	f := setupPermissions(t)
	deal, _ := f.agreed(1500)
	path := "/orp/approve/" + f.onlyApproval(f.payer)["id"].(string)
	approve := func(csrf string) *httptest.ResponseRecorder {
		return postOwnerApprove(t, f.r, path, f.cookies[f.payer.owner], csrf, f.hosted.BaseURL, map[string]string{"Accept": "text/html,*/*"})
	}
	refused := approve("not-the-token")
	if refused.Code != http.StatusForbidden || !strings.HasPrefix(refused.Header().Get("Content-Type"), "text/html") || !strings.Contains(refused.Body.String(), "This form needs the owner&#39;s confirmation.") {
		t.Fatalf("refused: %d %v %s", refused.Code, refused.Header(), refused.Body.String())
	}
	assertApproveHeaders(t, refused)
	approved := approve(f.csrf[f.payer.owner])
	if approved.Code != http.StatusSeeOther || approved.Header().Get("Location") != "/owner/deals/"+deal {
		t.Fatalf("approved: %d %v %s", approved.Code, approved.Header(), approved.Body.String())
	}
	if left := f.approvals(f.payer); len(left) != 0 {
		t.Fatalf("still waiting: %v", left)
	}
	repeated := approve(f.csrf[f.payer.owner])
	if repeated.Code != http.StatusNotFound || !strings.Contains(repeated.Body.String(), "Back to your deals") {
		t.Fatalf("repeated: %d %s", repeated.Code, repeated.Body.String())
	}
}

func TestStandingOfferOpensOnlyItsDeals(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "ask"}})
	code, body := f.send(f.payer, "0.3", "offer", "", map[string]any{"terms": paidMention(1500), "limit": 1})
	if code != http.StatusOK {
		t.Fatalf("offer: %d %v", code, body)
	}
	item := f.onlyApproval(f.payer)
	if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK || item["kind"] != "offer" {
		t.Fatalf("list: %d %v", code, body)
	}
	take := func(p party04) (int, map[string]any) {
		return f.send(p, "0.3", "accept", "", map[string]any{"offer": item["id"], "terms_hash": item["terms_hash"]})
	}
	code, body = take(f.publisher)
	if code != http.StatusOK || f.activate(f.publisher, body["deal"].(string)) != http.StatusOK {
		t.Fatalf("first deal: %d %v", code, body)
	}
	second := joinAuto(t, f.db, f.r)
	if code, body = take(second); code != http.StatusConflict || countRows(t, f.db, `SELECT COUNT(*) FROM orp_deals`) != 1 {
		t.Fatalf("over the limit: %d %v", code, body)
	}
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_offers SET deal_limit=2, expires_at=NOW()-INTERVAL '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if code, body = take(second); code != http.StatusNotFound {
		t.Fatalf("expired offer: %d %v", code, body)
	}
}

func TestOwnerEndsAManyPartyDeal(t *testing.T) {
	f := setupPermissions(t)
	partner := joinAuto(t, f.db, f.r)
	code, deal := f.send(f.publisher, "0.4", "offer", "", map[string]any{"terms": testTerms(), "parties": []any{
		map[string]any{"id": f.publisher.party, "role": "offerer", "required": true, "terms": map[string]any{"percent": 60}},
		map[string]any{"id": partner.party, "role": "acceptor", "required": true, "terms": map[string]any{"percent": 40}},
	}})
	if code != http.StatusOK {
		t.Fatalf("offer: %d %v", code, deal)
	}
	id := deal["deal"].(string)
	if code, body := acceptSeat(f.orp04Env, partner, deal); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("accept: %d %v", code, body)
	}
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"stop": "ask"}})
	if code, body := f.send(f.publisher, "0.3", "revoke", id, map[string]any{"scope": "deal", "reason": "owner_request"}); code != http.StatusOK || dealState(t, f.db, id) != "awaiting" {
		t.Fatalf("revoke: %d %v", code, body)
	}
	if code, body := approveDealAt(t, f.db, f.r, f.hosted.BaseURL, f.publisher.owner, id); code != http.StatusOK || dealState(t, f.db, id) != "revoked" {
		t.Fatalf("the owner's yes left the deal running: %d %v %s", code, body, dealState(t, f.db, id))
	}
}

func (f *permissionFixture) decide(p party04, action string) (int, map[string]any) {
	f.t.Helper()
	item := f.onlyApproval(p)
	return f.owner(p, http.MethodPost, "/approvals/"+item["id"].(string)+"/"+action, map[string]any{"terms_hash": item["terms_hash"]})
}

func TestBothOwnersAnswerAStandingOffer(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "auto", "publish": "auto"}})
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	code, offer := f.send(f.payer, "0.4", "offer", "", map[string]any{"terms": testTerms()})
	if code != http.StatusOK {
		t.Fatalf("offer: %d %v", code, offer)
	}
	listed := docBody(t, offer)
	code, deal := f.send(f.publisher, "0.4", "accept", "", map[string]any{"offer": listed["id"], "terms_hash": listed["terms_hash"]})
	if code != http.StatusOK {
		t.Fatalf("accept: %d %v", code, deal)
	}
	id := deal["deal"].(string)
	for _, owner := range []party04{f.publisher, f.payer} {
		if state := dealState(t, f.db, id); state != "awaiting" {
			t.Fatalf("the deal is %s before both owners answered", state)
		}
		if code, body := f.decide(owner, "approve"); code != http.StatusOK {
			t.Fatalf("approve: %d %v", code, body)
		}
	}
	if state := dealState(t, f.db, id); state != "active" {
		t.Fatalf("both owners said yes and the deal is %s", state)
	}
}

func TestOptionalPartyCannotEndARunningDeal(t *testing.T) {
	f := setupPermissions(t)
	partner := joinAuto(t, f.db, f.r)
	code, deal := f.send(f.publisher, "0.4", "offer", "", map[string]any{"terms": testTerms(), "parties": []any{
		map[string]any{"id": f.publisher.party, "role": "offerer", "required": true, "terms": map[string]any{"percent": 60}},
		map[string]any{"id": partner.party, "role": "acceptor", "required": true, "terms": map[string]any{"percent": 30}},
		map[string]any{"id": f.payer.party, "role": "member", "required": false, "terms": map[string]any{"percent": 10}},
	}})
	if code != http.StatusOK {
		t.Fatalf("offer: %d %v", code, deal)
	}
	id := deal["deal"].(string)
	for _, p := range []party04{partner, f.payer} {
		if code, body := acceptSeat(f.orp04Env, p, deal); code != http.StatusOK {
			t.Fatalf("accept: %d %v", code, body)
		}
	}
	if code, body := f.decide(f.payer, "decline"); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("an optional no ended the deal: %d %v %s", code, body, dealState(t, f.db, id))
	}
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_deals SET state='pending' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.send(f.payer, "0.3", "decline", id, map[string]any{"reason": "other"}); code != http.StatusConflict || dealState(t, f.db, id) != "pending" {
		t.Fatalf("an agent declined a running deal: %d", code)
	}
}

func TestAnsweredCounterCanBeAskedAgain(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"counter": "ask"}})
	code, body := f.propose(paidMention(1500))
	if code != http.StatusOK {
		t.Fatalf("propose: %d %v", code, body)
	}
	id := body["deal"].(string)
	for range 2 {
		if code, body := f.send(f.publisher, "0.3", "counter", id, map[string]any{"terms": paidMention(1800)}); code != http.StatusForbidden || body["reason"] != "owner_approval" {
			t.Fatalf("counter: %d %v", code, body)
		}
		if code, body := f.decide(f.publisher, "decline"); code != http.StatusOK {
			t.Fatalf("decline: %d %v", code, body)
		}
	}
}

func TestAcceptOfAnUnknownDealIsNotFound(t *testing.T) {
	f := setupPermissions(t)
	hash := strings.Repeat("a", 64)
	if code, body := f.send(f.publisher, "0.3", "accept", "deal_missing", map[string]any{"terms_hash": "sha256:" + hash}); code != http.StatusNotFound {
		t.Fatalf("unknown deal: %d %v", code, body)
	}
}

func TestSpaceApprovalCoversTheSpaceThatWasShown(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "ask"}})
	putSpace(t, f.r, f.payer.token, f.payer.party, "m_space_seen", "sp_seen")
	item := f.onlyApproval(f.payer)
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_spaces SET space=jsonb_set(space,'{title}','"Changed"')`); err != nil {
		t.Fatal(err)
	}
	path := "/approvals/sp_seen/approve"
	if code, _ := f.owner(f.payer, http.MethodPost, path, map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusConflict {
		t.Fatalf("a changed space was listed: %d", code)
	}
	if code, body := f.decide(f.payer, "approve"); code != http.StatusOK {
		t.Fatalf("list: %d %v", code, body)
	}
}

func TestRefusedStopRestoresAnOpenDeal(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"stop": "ask"}})
	id, agreed := f.agreed(1500)
	code, body := f.send(f.publisher, "0.3", "revoke", id, map[string]any{"scope": "deal", "reason": "owner_request"})
	if code != http.StatusOK || strings.Contains(mustJSON(body), "held_from") {
		t.Fatalf("revoke: %d %v", code, body)
	}
	if code, body := f.decide(f.publisher, "decline"); code != http.StatusOK || dealState(t, f.db, id) != "awaiting" {
		t.Fatalf("decline: %d %v", code, body)
	}
	if item := f.onlyApproval(f.payer); item["terms_hash"] != agreed["terms_hash"] {
		t.Fatalf("the payer's question is gone: %v", item)
	}
	if code, body := f.decide(f.payer, "approve"); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("approve: %d %v", code, body)
	}
}

func TestTwoOwnersAreAskedInTurn(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"publish": "auto"}})
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	code, deal := f.send(f.payer, "0.4", "offer", "", map[string]any{"terms": testTerms(), "parties": percentParties([]party04{f.payer, f.publisher})})
	if code != http.StatusOK {
		t.Fatalf("offer: %d %v", code, deal)
	}
	id := deal["deal"].(string)
	if code, body := acceptSeat(f.orp04Env, f.publisher, deal); code != http.StatusOK || strings.Contains(mustJSON(body), "held_from") {
		t.Fatalf("accept: %d %v", code, body)
	}
	for _, owner := range []party04{f.publisher, f.payer} {
		if code, body := f.decide(owner, "approve"); code != http.StatusOK {
			t.Fatalf("approve: %d %v", code, body)
		}
	}
	if state := dealState(t, f.db, id); state != "active" {
		t.Fatalf("both owners said yes and the deal is %s", state)
	}
}

func TestAgentListsItsDeals(t *testing.T) {
	f := setupPermissions(t)
	older, _ := f.agreed(1500)
	code, newer := f.propose(paidMention(1600))
	if code != http.StatusOK {
		t.Fatalf("propose: %d %v", code, newer)
	}
	list := func(p party04) []any {
		t.Helper()
		rec, body := postJSON(t, f.r, http.MethodGet, "/orp/deals", nil, bearerHeader(p.token))
		deals, _ := body["deals"].([]any)
		if rec.Code != http.StatusOK {
			t.Fatalf("deals: %d %s", rec.Code, rec.Body)
		}
		return deals
	}
	for _, p := range []party04{f.payer, f.publisher} {
		deals := list(p)
		if len(deals) != 2 {
			t.Fatalf("deals %v", deals)
		}
		first, second := deals[0].(map[string]any), deals[1].(map[string]any)
		if first["deal"] != newer["deal"] || first["state"] != "proposed" || second["deal"] != older {
			t.Fatalf("deals %v", deals)
		}
	}
	if deals := list(joinAuto(t, f.db, f.r)); len(deals) != 0 {
		t.Fatalf("a stranger sees %v", deals)
	}
	if rec, _ := postJSON(t, f.r, http.MethodGet, "/orp/deals", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no bearer: %d", rec.Code)
	}
}
