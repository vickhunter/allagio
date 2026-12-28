package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
)

func (f *permissionFixture) acts(p party04) []map[string]any {
	f.t.Helper()
	var acts []map[string]any
	for _, act := range f.do(p, http.MethodGet, "/acts", nil, http.StatusOK)["acts"].([]any) {
		acts = append(acts, act.(map[string]any))
	}
	return acts
}

func steps(acts []map[string]any) []string {
	names := []string{}
	for _, act := range acts {
		names = append(names, act["kind"].(string)+" "+act["step"].(string))
	}
	return names
}

func (f *permissionFixture) undo(p party04, act map[string]any, want int) {
	f.t.Helper()
	f.do(p, http.MethodPost, "/acts/"+act["id"].(string)+"/undo", nil, want)
}

func TestOwnerTakesBackAnOfferTheirAgentSent(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "auto", "accept": "ask"}})
	_, body := f.propose(paidMention(1500))
	id := body["deal"].(string)
	act := f.acts(f.payer)[0]
	if act["step"] != "propose" || act["subject"] != id || act["undoable"] != true || act["title"] == "" {
		t.Fatalf("act %v", act)
	}
	f.undo(f.publisher, act, http.StatusNotFound)
	f.undo(f.payer, act, http.StatusOK)
	if deal := f.deal(f.publisher, id); deal["state"] != "declined" {
		t.Fatalf("the offer is still open: %v", deal)
	}
	if after := f.acts(f.payer)[0]; after["undoable"] != false || after["undone_at"] == nil {
		t.Fatalf("after %v", after)
	}
	f.undo(f.payer, act, http.StatusConflict)
}

func TestAnAnswerFromTheOtherSideEndsTheUndo(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "auto"}})
	_, body := f.propose(paidMention(1500))
	id := body["deal"].(string)
	act := f.acts(f.payer)[0]
	if code, reply := f.send(f.publisher, "0.3", "counter", id, map[string]any{"terms": paidMention(2500)}); code != http.StatusOK {
		t.Fatalf("counter %d %v", code, reply)
	}
	f.undo(f.payer, act, http.StatusConflict)
	if deal := f.deal(f.payer, id); deal["state"] != "proposed" {
		t.Fatalf("their counter was refused: %v", deal)
	}
	counter := f.acts(f.publisher)[0]
	if counter["step"] != "counter" || counter["undoable"] != true {
		t.Fatalf("counter %v", counter)
	}
	if code, reply := f.send(f.payer, "0.3", "decline", id, map[string]any{}); code != http.StatusOK {
		t.Fatalf("decline %d %v", code, reply)
	}
	if acts := f.acts(f.payer); acts[0]["step"] != "decline" || acts[0]["undoable"] != false {
		t.Fatalf("a refusal is final: %v", acts)
	}
}

func TestOnlyWhatTheAgentDidAloneIsShown(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "ask", "accept": "ask"}})
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	f.propose(paidMention(1500))
	if acts := f.acts(f.payer); len(acts) != 0 {
		t.Fatalf("the offer still waits for its owner: %v", acts)
	}
	if code, body := f.decide(f.payer, "approve"); code != http.StatusOK {
		t.Fatalf("approve %d %v", code, body)
	}
	if acts := f.acts(f.payer); len(acts) != 0 {
		t.Fatalf("the owner sent it: %v", acts)
	}
	deal := f.do(f.publisher, http.MethodGet, "/deals", nil, http.StatusOK)["deals"].([]any)[0].(map[string]any)
	f.accept(deal["id"].(string), f.deal(f.publisher, deal["id"].(string))["terms_hash"].(string))
	if acts := f.acts(f.publisher); len(acts) != 0 {
		t.Fatalf("the yes still waits for its owner: %v", acts)
	}
}

func TestAYesOfTheAgentAloneCanBeTakenBackUntilTheDealStarts(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	alone := map[string]any{"steps": map[string]any{"propose": "auto", "accept": "auto"}, "max_per_deal": usd(5000)}
	f.permit(f.payer, alone)
	f.permit(f.publisher, alone)
	id, _ := f.agreed(1500)
	yes := f.acts(f.publisher)[0]
	if yes["step"] != "accept" || yes["undoable"] != true {
		t.Fatalf("yes %v", yes)
	}
	f.undo(f.publisher, yes, http.StatusOK)
	if deal := f.deal(f.payer, id); deal["state"] != "declined" {
		t.Fatalf("deal %v", deal)
	}
	id, _ = f.agreed(1500)
	if code := f.activate(f.payer, id); code != http.StatusOK {
		t.Fatalf("activate %d", code)
	}
	yes = f.acts(f.publisher)[0]
	if yes["subject"] != id || yes["undoable"] != false {
		t.Fatalf("the deal started: %v", yes)
	}
	f.undo(f.publisher, yes, http.StatusConflict)
}

func TestUndoNeverRefusesTermsTheOwnerHasNotSeen(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"propose": "auto"}})
	_, body := f.propose(paidMention(1500))
	id := body["deal"].(string)
	seen, _, err := f.db.GetORPDeal(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if code, reply := f.send(f.publisher, "0.3", "counter", id, map[string]any{"terms": paidMention(2500)}); code != http.StatusOK {
		t.Fatalf("counter %d %v", code, reply)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	answer := bufferAnswer(c, func(c *gin.Context) {
		f.hosted.Deals.sendAsOwner(c, seen, "decline", f.payer.owner, map[string]any{}, f.hosted.Deals.declineTerms(seen.TermsHash))
	})
	if deal := f.deal(f.payer, id); answer.status != http.StatusConflict || deal["state"] != "proposed" {
		t.Fatalf("answer %d, deal %v", answer.status, deal)
	}
}

func TestANewListingEndsTheUndoOfTheOldOne(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	space := f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)["id"].(string)
	f.do(f.payer, http.MethodPost, "/spaces/"+space+"/withdraw", nil, http.StatusOK)
	f.do(f.payer, http.MethodPatch, "/spaces/"+space, map[string]any{"version": f.version(f.payer, space), "title": "Back again"}, http.StatusOK)
	f.expire(request)
	f.do(f.payer, http.MethodPost, "/requests/"+request+"/renew", nil, http.StatusOK)
	for _, act := range f.acts(f.payer) {
		if act["undoable"] != false {
			t.Fatalf("this would take down the owner's own listing: %v", act)
		}
		f.undo(f.payer, act, http.StatusConflict)
	}

	f.expire(request)
	f.request(f.payer, http.MethodPost, "/"+request+"/renew", nil, http.StatusOK)
	if acts := f.acts(f.payer); len(acts) != 3 || acts[0]["kind"] != "request" || acts[0]["undoable"] != true {
		t.Fatalf("the agent showed it again: %v", acts)
	}
}

func TestOwnerTakesDownWhatTheirAgentListed(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	space := f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)["id"].(string)
	f.spaces(f.payer, http.MethodPatch, "/"+space, map[string]any{"title": "Notes on AI"}, http.StatusOK)
	acts := f.acts(f.payer)
	if got := steps(acts); !slices.Equal(got, []string{"space list", "request list"}) {
		t.Fatalf("acts %v", got)
	}
	for _, act := range acts {
		f.undo(f.payer, act, http.StatusOK)
	}
	if left := f.found(f.publisher); len(left) != 0 {
		t.Fatalf("still found: %v", left)
	}
	if status := f.spaces(f.payer, http.MethodGet, "", nil, http.StatusOK)["spaces"].([]any)[0].(map[string]any)["status"]; status != "withdrawn" {
		t.Fatalf("space %v", status)
	}
	f.request(f.publisher, http.MethodGet, "/"+request, nil, http.StatusNotFound)

	f.do(f.payer, http.MethodPost, "/spaces", with(blog(), "url", "https://other.example/blog"), http.StatusCreated)
	if len(f.acts(f.payer)) != 2 {
		t.Fatal("the owner's own listing counts as the agent's")
	}
}

func TestMonthShowsWhatTheLimitCounts(t *testing.T) {
	f := setupPermissions(t)
	month := f.do(f.payer, http.MethodGet, "/month", nil, http.StatusOK)
	if len(month["spent"].([]any)) != 0 || len(month["earned"].([]any)) != 0 {
		t.Fatalf("an empty month %v", month)
	}
	f.runningDeal(paidMention(1500))
	ctx := context.Background()
	if _, err := f.db.Pool.Exec(ctx, `
INSERT INTO orp_payouts(id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party, state, amount_minor, currency, rail, basis, answered_at, created_at)
SELECT 'pay_' || state || days, d.id, 'pay_' || state || days, $1::uuid, 'a', $2::uuid, 'b', state, 700, 'EUR', 'manual', 'fixed', NOW() - make_interval(days => days), NOW()
FROM (SELECT id FROM orp_deals LIMIT 1) d, (VALUES ('paid', 0), ('paid', 40), ('sent', 0)) AS p(state, days)`, f.payer.owner, f.publisher.owner); err != nil {
		t.Fatal(err)
	}
	spent := f.do(f.payer, http.MethodGet, "/month", nil, http.StatusOK)["spent"].([]any)[0].(map[string]any)
	counted, err := f.db.SpentThisMonth(ctx, f.payer.owner, "", spent["currency"].(string))
	if err != nil || spent["amount_minor"] != float64(counted) || counted != 1500 {
		t.Fatalf("spent %v, the limit counts %d %v", spent, counted, err)
	}
	earned := f.do(f.publisher, http.MethodGet, "/month", nil, http.StatusOK)["earned"].([]any)
	if len(earned) != 1 || earned[0].(map[string]any)["amount_minor"] != 700.0 {
		t.Fatalf("earned %v", earned)
	}
}
