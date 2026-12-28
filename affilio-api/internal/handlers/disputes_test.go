package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type disputeFixture struct {
	*tradeFixture
	id string
}

func keptMention() map[string]any {
	return map[string]any{
		"title": "A mention for ten days", "kind": "sponsored",
		"disclosure": map[string]any{"label": "Affiliate link", "lang": "en"},
		"obligations": []any{
			map[string]any{
				"id": "placement", "action": "place", "by": "acceptor", "content": map[string]any{"direct": true},
				"destination": "https://app.example/start", "keep": "P10D", "proof": []any{"proof_url"},
			},
			map[string]any{
				"id": "pay", "action": "pay", "by": "offerer", "per": "placement", "after": "placement",
				"amount": map[string]any{"amount_minor": 1500, "currency": "USD"},
			},
		},
	}
}

func setupDispute(t *testing.T, terms map[string]any) *disputeFixture {
	t.Helper()
	f := &disputeFixture{tradeFixture: setupTrades(t)}
	f.id = f.runningDeal(terms)
	return f
}

// verified is a deal whose mention was found and whose money is on hold.
func verifiedMention(t *testing.T) *disputeFixture {
	t.Helper()
	f := setupDispute(t, keptMention())
	f.report(f.id, map[string]any{"proof_url": mentionPage})
	f.inboxText(f.payer)
	f.wants("active", "verified", "held")
	return f
}

func (f *disputeFixture) dispute(p party04, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	return f.owner(p, http.MethodPost, "/deals/"+f.id+"/dispute", body)
}

func (f *disputeFixture) says(p party04, body map[string]any) map[string]any {
	f.t.Helper()
	code, reply := f.dispute(p, body)
	if code != http.StatusOK {
		f.t.Fatalf("dispute %v: %d %v", body, code, reply)
	}
	return f.last(p)
}

func (f *disputeFixture) refuses(p party04, want int, body map[string]any) {
	f.t.Helper()
	if code, reply := f.dispute(p, body); code != want {
		f.t.Fatalf("dispute %v: %d %v, want %d", body, code, reply, want)
	}
}

func opening(obligation, claim string) map[string]any {
	return map[string]any{"action": "open", "obligation": obligation, "claim": claim, "statement": "It is not what we agreed."}
}

// last is the newest dispute as one side sees it.
func (f *disputeFixture) last(p party04) map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/deals/"+f.id, nil)
	if code != http.StatusOK {
		f.t.Fatalf("deal: %d %v", code, body)
	}
	disputes, _ := body["deal"].(map[string]any)["disputes"].([]any)
	if len(disputes) == 0 {
		return nil
	}
	return disputes[len(disputes)-1].(map[string]any)
}

func (f *disputeFixture) row() map[string]any {
	f.t.Helper()
	return obligationRow(f.t, f.db, f.id, "placement")
}

func (f *disputeFixture) money() string {
	f.t.Helper()
	var state string
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT COALESCE((SELECT state FROM orp_payouts WHERE deal_id=$1), '')`, f.id).Scan(&state); err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f *disputeFixture) wants(deal, work, money string) {
	f.t.Helper()
	got := []string{dealState(f.t, f.db, f.id), str(f.row()["state"]), f.money()}
	if !slices.Equal(got, []string{deal, work, money}) {
		f.t.Fatalf("deal, work, money: %v, want %v (row %v)", got, []string{deal, work, money}, f.row())
	}
}

func (f *disputeFixture) ended(outcome string) map[string]any {
	f.t.Helper()
	last := f.last(f.payer)
	if last["outcome"] != outcome || last["ended_at"] == nil {
		f.t.Fatalf("outcome %v, want %s", last, outcome)
	}
	return last
}

func (f *disputeFixture) nextDay() {
	f.t.Helper()
	f.later(25 * time.Hour)
	f.sweep()
}

func (f *disputeFixture) counted() (n int) {
	f.t.Helper()
	events, err := f.host.repEvents(context.Background(), f.publisher.party)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, event := range events {
		if event.Weight < 0 {
			n++
		}
	}
	return n
}

func TestAMissingMentionThatComesBackCostsNothing(t *testing.T) {
	f := verifiedMention(t)
	until := moment(t, f.row()["keep_until"])
	good := f.page
	f.page = "<p>nothing here</p>"
	f.nextDay()
	f.wants("active", "verified", "held")
	f.nextDay()
	f.wants("disputed", "failed", "held")
	open := f.last(f.publisher)
	if open["opened_by"] != "allagio" || moment(t, open["repair_by"]).Sub(f.clock) != days(7) || f.counted() != 0 {
		t.Fatalf("repair: %v, counted %d", open, f.counted())
	}
	f.nextDay()
	f.page = good
	f.nextDay()
	f.wants("active", "verified", "held")
	if ended := f.ended("checked"); ended["found"] != true {
		t.Fatalf("ended %v", ended)
	}
	if got := moment(t, f.row()["keep_until"]).Sub(until); got != 75*time.Hour {
		t.Fatalf("the period grew by %s", got)
	}
	if f.counted() != 0 {
		t.Fatal("a repaired mention cost reputation")
	}

	f.page = "<p>nothing here</p>"
	f.later(days(7))
	f.sweep()
	f.nextDay()
	f.wants("active", "failed", "reversed")
	if ended := f.ended("checked"); ended["found"] != false || f.counted() != 1 {
		t.Fatalf("gone again: %v, counted %d", ended, f.counted())
	}
}

func TestThePublisherShowsTheRepairAtOnce(t *testing.T) {
	f := verifiedMention(t)
	good := f.page
	f.page = "<p>nothing here</p>"
	f.nextDay()
	f.nextDay()
	if code, _ := f.send(f.publisher, "0.3", "execute", f.id, map[string]any{"obligation": "placement", "proof_url": mentionPage}); code != http.StatusConflict {
		t.Fatalf("a page without the mention: %d", code)
	}
	f.wants("disputed", "failed", "held")
	f.page = good
	f.report(f.id, map[string]any{"proof_url": mentionPage})
	f.wants("active", "verified", "held")
	f.ended("checked")
}

func TestAMentionThatStaysAwayFailsAfterSevenDays(t *testing.T) {
	f := verifiedMention(t)
	f.status = http.StatusNotFound
	for range 2 {
		f.nextDay()
	}
	for range 6 {
		f.nextDay()
		f.wants("disputed", "failed", "held")
	}
	f.nextDay()
	f.wants("active", "failed", "reversed")
	if ended := f.ended("checked"); ended["found"] != false || f.counted() != 1 {
		t.Fatalf("ended %v, counted %d", ended, f.counted())
	}
	if code, _ := f.send(f.publisher, "0.3", "execute", f.id, map[string]any{"obligation": "placement", "proof_url": mentionPage}); code != http.StatusConflict {
		t.Fatalf("a failed obligation was claimed again: %d", code)
	}
	if !strings.Contains(f.inboxText(f.publisher), `"at_fault":"`+f.publisher.party) {
		t.Fatal("the publisher was not told how it ended")
	}
}

func TestAPageThatCannotBeReadBlamesNobody(t *testing.T) {
	f := verifiedMention(t)
	until := moment(t, f.row()["keep_until"])
	f.status = http.StatusForbidden
	f.nextDay()
	f.nextDay()
	f.nextDay()
	f.wants("active", "verified", "held")
	if text := f.inboxText(f.payer); strings.Count(text, `"result":"partial"`) != 1 || !strings.Contains(text, "not_public") {
		t.Fatal("the payer was not told once")
	}
	f.status = http.StatusOK
	f.nextDay()
	if got := moment(t, f.row()["keep_until"]).Sub(until); got != 75*time.Hour || f.row()["unread_since"] != nil {
		t.Fatalf("the period grew by %s, row %v", got, f.row())
	}
}

func TestAllagioChecksWhatAPartyClaims(t *testing.T) {
	f := verifiedMention(t)
	f.later(time.Hour)
	if open := f.says(f.payer, opening("placement", "not_done")); open["opened_by"] != "you" || f.last(f.publisher)["opened_by"] != "them" {
		t.Fatalf("open %v", open)
	}
	f.sweep()
	f.wants("active", "verified", "held")
	if ended := f.ended("checked"); ended["found"] != true {
		t.Fatalf("ended %v", ended)
	}
	f.refuses(f.payer, http.StatusConflict, opening("placement", "not_done"))

	f.page = "<p>nothing here</p>"
	f.later(time.Hour)
	f.says(f.publisher, opening("placement", "other"))
	f.later(days(7))
	f.sweep()
	f.nextDay()
	if repair := f.last(f.payer); repair["repair_by"] == nil || repair["opened_by"] != "them" {
		t.Fatalf("the open dispute did not become a repair: %v", repair)
	}
	f.refuses(f.publisher, http.StatusConflict, map[string]any{"action": "withdraw"})
}

func TestADisputeNobodySettlesEndsWithoutBlame(t *testing.T) {
	f := setupDispute(t, newsletterTerms(t))
	f.report(f.id, map[string]any{})
	open := f.says(f.publisher, opening("placement", "other"))
	if moment(t, open["answer_by"]).Sub(f.clock) != days(7) || moment(t, open["ends_at"]).Sub(f.clock) != days(14) {
		t.Fatalf("limits %v", open)
	}
	f.later(days(13))
	f.sweep()
	f.wants("disputed", "claimed", "")
	f.nextDay()
	f.wants("active", "claimed", "")
	if ended := f.ended("not_settled"); ended["answered_at"] != nil || f.counted() != 0 {
		t.Fatalf("ended %v", ended)
	}
	if f.confirmation(f.payer, f.id) != nil {
		t.Fatal("the sponsor is still reminded")
	}
	f.refuses(f.publisher, http.StatusConflict, opening("placement", "other"))
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/confirm", map[string]any{"obligation": "placement", "ran": true}); code != http.StatusOK {
		t.Fatalf("a late yes: %d %v", code, body)
	}
	if row := f.row(); row["state"] != "verified" || row["unsettled"] != nil {
		t.Fatalf("row %v", row)
	}
}

func TestADeniedMentionIsOpenAgainWhenNobodySettlesIt(t *testing.T) {
	f := setupDispute(t, newsletterTerms(t))
	f.report(f.id, map[string]any{})
	answer := func(ran bool) {
		if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/confirm", map[string]any{"obligation": "placement", "ran": ran}); code != http.StatusOK {
			t.Fatalf("answer %v: %d %v", ran, code, body)
		}
	}
	answer(false)
	f.says(f.publisher, opening("placement", "bad_receipt"))
	f.later(days(14))
	f.sweep()
	f.wants("active", "claimed", "")

	other := setupDispute(t, newsletterTerms(t))
	other.report(other.id, map[string]any{})
	f = other
	answer(false)
	f.says(f.publisher, opening("placement", "bad_receipt"))
	answer(true)
	if f.ended("settled"); f.row()["state"] != "verified" {
		t.Fatalf("a changed answer: %v", f.row())
	}
}

func TestBothSidesAgreeOnAWayOut(t *testing.T) {
	for _, tc := range []struct{ wayOut, work, money string }{
		{"redo", "pending", "held"},
		{"none", "verified", "held"},
		{"void", "verified", "held"},
	} {
		t.Run(tc.wayOut, func(t *testing.T) {
			f := verifiedMention(t)
			body := opening("placement", "other")
			body["remedy"] = tc.wayOut
			f.says(f.payer, body)
			if seen := f.last(f.publisher); seen["way_out"] != tc.wayOut || !slices.Equal(seen["agreed_by"].([]any), []any{"them"}) {
				t.Fatalf("proposal %v", seen)
			}
			f.wants("disputed", "verified", "held")
			f.says(f.publisher, map[string]any{"action": "respond", "remedy": tc.wayOut})
			f.wants("active", tc.work, tc.money)
			f.ended("settled")
		})
	}
	t.Run("another proposal needs a new yes", func(t *testing.T) {
		f := verifiedMention(t)
		body := opening("placement", "other")
		body["remedy"] = "redo"
		f.says(f.payer, body)
		f.says(f.publisher, map[string]any{"action": "respond", "remedy": "none"})
		f.wants("disputed", "verified", "held")
		f.refuses(f.payer, http.StatusBadRequest, map[string]any{"action": "respond", "remedy": "refund"})
	})
	t.Run("work that was not done", func(t *testing.T) {
		for wayOut, state := range map[string]string{"void": "revoked", "pay": "waived"} {
			f := setupDispute(t, keptMention())
			body := opening("placement", "not_done")
			body["remedy"] = wayOut
			f.says(f.payer, body)
			f.says(f.publisher, map[string]any{"action": "respond", "remedy": wayOut})
			if f.row()["state"] != state {
				t.Fatalf("%s: %v", wayOut, f.row())
			}
			f.inboxText(f.payer)
			if owed := f.money(); (owed != "") != (wayOut == "pay") {
				t.Fatalf("%s: money %q", wayOut, owed)
			}
			if code, _ := f.send(f.publisher, "0.3", "execute", f.id, map[string]any{"obligation": "placement", "proof_url": mentionPage}); wayOut == "void" && code != http.StatusConflict {
				t.Fatalf("a voided obligation was claimed: %d", code)
			}
		}
	})
}

func TestAnAgentAgreesOnlyWithinItsPermission(t *testing.T) {
	f := verifiedMention(t)
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	body := opening("placement", "other")
	body["remedy"] = "void"
	f.says(f.payer, body)
	agree := map[string]any{"action": "respond", "remedy": "void"}
	if code, reply := f.send(f.publisher, "0.3", "dispute", f.id, agree); code != http.StatusOK {
		t.Fatalf("answer: %d %v", code, reply)
	}
	if seen := f.last(f.payer); seen["answered_at"] == nil || seen["ended_at"] != nil {
		t.Fatalf("an agent agreed for its owner: %v", seen)
	}
	f.says(f.publisher, agree)
	f.ended("settled")
}

func TestOnlyTheOpenerWithdrawsAndNotForEver(t *testing.T) {
	f := verifiedMention(t)
	for range maxWithdrawn {
		f.says(f.payer, opening("placement", "other"))
		f.refuses(f.publisher, http.StatusForbidden, map[string]any{"action": "withdraw"})
		f.says(f.payer, map[string]any{"action": "withdraw"})
		f.ended("withdrawn")
		f.wants("active", "verified", "held")
	}
	f.refuses(f.payer, http.StatusConflict, opening("placement", "other"))
}

func TestADisputeAboutAPaymentEndsWhenItArrives(t *testing.T) {
	f := setupDispute(t, newsletterTerms(t))
	f.report(f.id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/confirm", map[string]any{"obligation": "placement", "ran": true}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	payout := f.payment(f.publisher, f.id)
	f.says(f.publisher, opening("payment", "not_paid"))
	pay := func(p party04, answer string) {
		if code, body := f.owner(p, http.MethodPost, "/deals/"+f.id+"/payouts/"+payout["id"].(string), map[string]any{"answer": answer}); code != http.StatusOK {
			t.Fatalf("%s: %d %v", answer, code, body)
		}
	}
	if payout["state"] == "payable" {
		pay(f.payer, "sent")
	}
	pay(f.publisher, "confirm")
	if ended := f.ended("settled"); ended["way_out"] != "pay" || f.row()["state"] != "verified" {
		t.Fatalf("ended %v", ended)
	}
}

func TestDisputesCarryNoPersonalData(t *testing.T) {
	f := verifiedMention(t)
	body := opening("placement", "other")
	body["statement"] = "Write to someone@example.com"
	f.refuses(f.payer, http.StatusBadRequest, body)
	f.refuses(f.payer, http.StatusNotFound, opening("nothing", "other"))
	f.refuses(f.payer, http.StatusBadRequest, map[string]any{"action": "open", "obligation": "placement", "claim": "other"})
	f.refuses(f.payer, http.StatusBadRequest, map[string]any{"action": "resolve"})
	f.says(f.payer, opening("placement", "other"))
	rec, read := postJSON(t, f.r, http.MethodGet, "/orp/deals/"+f.id+"/disputes", nil, bearerHeader(f.publisher.token))
	if list, _ := read["disputes"].([]any); rec.Code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["opened_by"] != "them" {
		t.Fatalf("the agent reads %d %v", rec.Code, read)
	}
	stranger := joinDefault(t, f.r)
	if rec, _ := postJSON(t, f.r, http.MethodGet, "/orp/deals/"+f.id+"/disputes", nil, bearerHeader(stranger.token)); rec.Code != http.StatusNotFound {
		t.Fatalf("a stranger reads disputes: %d", rec.Code)
	}
}

func TestAnEmptiedSlotGetsTimeToComeBack(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.mention(id)
	ends := moment(t, placement(f.view(f.payer, id), "you", 0)["ends_at"])
	empty := func(on bool) {
		if code, body := f.owner(f.payer, http.MethodPut, "/slots/"+f.slot, map[string]any{"empty": on}); code != http.StatusOK {
			t.Fatalf("empty %v: %d %v", on, code, body)
		}
	}
	empty(true)
	f.later(25 * time.Hour)
	f.sweep()
	if state := dealState(t, f.db, id); state != "disputed" {
		t.Fatalf("state %s", state)
	}
	f.later(days(1))
	empty(false)
	f.sweep()
	view := f.view(f.payer, id)
	if state := dealState(t, f.db, id); state != "active" || view["state"] != "running" {
		t.Fatalf("refilled: %s %v", state, view)
	}
	if got := moment(t, placement(view, "you", 0)["ends_at"]).Sub(ends); got != 49*time.Hour {
		t.Fatalf("the card runs %s longer", got)
	}
	empty(true)
	f.later(25 * time.Hour)
	f.sweep()
	if row := obligationRow(t, f.db, id, "first"); row["state"] != "failed" || dealState(t, f.db, id) != "active" {
		t.Fatalf("emptied again: %v", row)
	}
	wantActions(t, f.view(f.publisher, id), "pause", "extend", "end")

	empty(false)
	f.see()
	if row := obligationRow(t, f.db, id, "second"); row["state"] != "verified" {
		t.Fatalf("the next card did not start: %v", row)
	}
	f.must(f.publisher, id, "extend", nil)
	f.see()
	if row := obligationRow(t, f.db, id, "first"); row["state"] != "pending" {
		t.Fatalf("a card came back while another was up: %v", row)
	}
	if state := placement(f.view(f.payer, id), "you", 0)["state"]; state != "planned" {
		t.Fatalf("the first card is %v", state)
	}
}

func (f *disputeFixture) review(p party04, dispute any, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	return f.owner(p, http.MethodPost, "/deals/"+f.id+"/disputes/"+str(dispute)+"/review", body)
}

func (f *disputeFixture) operator(method, path string, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	r := gin.New()
	r.GET("/queue", f.host.CheckReviews)
	r.POST("/:id/answer", f.host.AnswerCheckReview)
	raw, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(raw)))
	reply, _ := decodeObject(rec.Body.Bytes())
	return rec.Code, reply
}

func (f *disputeFixture) answers(wrong bool) {
	f.t.Helper()
	_, queue := f.operator(http.MethodGet, "/queue", nil)
	for _, item := range queue["reviews"].([]any) {
		review := item.(map[string]any)["review"].(map[string]any)
		if review["deal"] != f.id {
			continue
		}
		if code, body := f.operator(http.MethodPost, "/"+str(review["id"])+"/answer", map[string]any{"wrong": wrong, "reason": "I opened the page."}); code != http.StatusOK {
			f.t.Fatalf("answer: %d %v", code, body)
		}
		return
	}
	f.t.Fatalf("not in the queue: %v", queue)
}

func removedMention(t *testing.T) *disputeFixture {
	t.Helper()
	f := verifiedMention(t)
	f.page = "<p>nothing here</p>"
	for range 9 {
		f.nextDay()
	}
	f.wants("active", "failed", "reversed")
	return f
}

func TestAPersonCorrectsAWrongCheck(t *testing.T) {
	f := removedMention(t)
	ended := f.ended("checked")
	if !slices.Contains(ended["can"].([]any), any("review")) || f.counted() != 1 {
		t.Fatalf("ended %v, counted %d", ended, f.counted())
	}
	if code, _ := f.review(f.publisher, ended["id"], map[string]any{"reason": " "}); code != http.StatusBadRequest {
		t.Fatalf("no reason: %d", code)
	}
	if code, body := f.review(f.publisher, ended["id"], map[string]any{"reason": "The page was there all the time."}); code != http.StatusOK {
		t.Fatalf("ask: %d %v", code, body)
	}
	if code, _ := f.review(f.payer, ended["id"], map[string]any{"reason": "Me too."}); code != http.StatusConflict {
		t.Fatalf("a second open review: %d", code)
	}
	f.answers(true)
	f.wants("active", "verified", "held")
	reviews := f.last(f.publisher)["reviews"].([]any)
	if review := reviews[0].(map[string]any); review["corrected"] != true || review["asked_by"] != "you" || review["answer"] != "I opened the page." {
		t.Fatalf("review %v", review)
	}
	if f.counted() != 0 {
		t.Fatal("a wrong check still counts")
	}
}

func TestACheckIsLookedAtAgainOnlyWithNewEvidence(t *testing.T) {
	f := removedMention(t)
	id := f.ended("checked")["id"]
	evidence := func(url string) map[string]any {
		return map[string]any{"reason": "It is there.", "evidence": []any{map[string]any{"url": url}}}
	}
	if code, body := f.review(f.publisher, id, evidence("https://blog.example/one")); code != http.StatusOK {
		t.Fatalf("ask: %d %v", code, body)
	}
	f.answers(false)
	f.wants("active", "failed", "reversed")
	if code, _ := f.review(f.publisher, id, evidence("https://blog.example/one")); code != http.StatusConflict {
		t.Fatalf("the same evidence: %d", code)
	}
	if code, body := f.review(f.publisher, id, evidence("https://blog.example/two")); code != http.StatusOK {
		t.Fatalf("new evidence: %d %v", code, body)
	}
	f.answers(true)
	f.wants("active", "verified", "held")
}

func TestACheckIsNotLookedAtAgainAfterThirtyDays(t *testing.T) {
	f := removedMention(t)
	f.later(days(30) + time.Hour)
	if code, _ := f.review(f.publisher, f.ended("checked")["id"], map[string]any{"reason": "Late."}); code != http.StatusConflict {
		t.Fatalf("late: %d", code)
	}
}

func TestAPersonFindsThatTheMentionWasMissing(t *testing.T) {
	f := verifiedMention(t)
	f.later(time.Hour)
	f.says(f.payer, opening("placement", "not_done"))
	f.sweep()
	if code, body := f.review(f.payer, f.ended("checked")["id"], map[string]any{"reason": "It is hidden."}); code != http.StatusOK {
		t.Fatalf("ask: %d %v", code, body)
	}
	f.answers(true)
	f.wants("active", "failed", "reversed")
	if f.counted() != 1 {
		t.Fatalf("counted %d", f.counted())
	}
}

func TestAnUnreadablePageDelaysTheEndOfARepair(t *testing.T) {
	f := verifiedMention(t)
	good := f.page
	f.page = "<p>nothing here</p>"
	f.nextDay()
	f.nextDay()
	f.status = http.StatusForbidden
	for range 9 {
		f.nextDay()
		f.wants("disputed", "failed", "held")
	}
	f.page, f.status = good, http.StatusOK
	f.nextDay()
	f.wants("active", "verified", "held")

	other := verifiedMention(t)
	other.page = "<p>nothing here</p>"
	other.nextDay()
	other.nextDay()
	other.status = http.StatusForbidden
	for range 14 {
		other.nextDay()
	}
	other.wants("active", "failed", "reversed")
	notes := other.ended("checked")["notes"].([]any)
	if last := notes[len(notes)-1].(map[string]any); last["by"] != "allagio" || !strings.Contains(str(last["text"]), "could not open") {
		t.Fatalf("notes %v", notes)
	}
}

func TestTheRecordSaysOnlyWhatTheLastLookSaw(t *testing.T) {
	f := verifiedMention(t)
	f.page = "<p>nothing here</p>"
	f.nextDay()
	f.nextDay()
	f.status = http.StatusForbidden
	f.nextDay()
	f.status = http.StatusOK
	for range 6 {
		f.nextDay()
	}
	f.wants("active", "failed", "reversed")
	if notes := f.ended("checked")["notes"].([]any); len(notes) != 0 {
		t.Fatalf("notes %v", notes)
	}
}

func TestWithdrawNamesTheRightDispute(t *testing.T) {
	f := verifiedMention(t)
	f.says(f.payer, opening("placement", "other"))
	f.later(time.Hour)
	f.says(f.payer, opening("pay", "invalid_traffic"))
	f.refuses(f.payer, http.StatusConflict, map[string]any{"action": "withdraw"})
	f.says(f.payer, map[string]any{"action": "withdraw", "obligation": "placement"})
	if open := f.last(f.payer); open["obligation"] != "pay" || open["ended_at"] != nil {
		t.Fatalf("the wrong dispute was withdrawn: %v", open)
	}
}

func TestAgreeingAfterAFailedCheckBringsTheMoneyBack(t *testing.T) {
	for wayOut, want := range map[string][]string{"redo": {"active", "pending", "held"}, "pay": {"active", "waived", "held"}} {
		f := removedMention(t)
		body := opening("placement", "other")
		body["remedy"] = wayOut
		f.says(f.publisher, body)
		f.says(f.payer, map[string]any{"action": "respond", "remedy": wayOut})
		f.wants(want[0], want[1], want[2])
		if f.counted() != 1 {
			t.Fatalf("%s: the failed check no longer counts", wayOut)
		}
		if wayOut == "pay" {
			continue
		}
		page := map[string]any{"obligation": "placement", "proof_url": mentionPage}
		f.send(f.publisher, "0.3", "execute", f.id, page)
		f.page = `<p>Affiliate link</p><a rel="sponsored" href="https://app.example/start">The app</a>`
		f.later(time.Hour)
		if code, reply := f.send(f.publisher, "0.3", "execute", f.id, page); code != http.StatusOK {
			t.Fatalf("a second try after redo: %d %v", code, reply)
		}
		f.wants("active", "verified", "held")
	}
}

func TestAnAgentCannotCancelWhatTheOtherSideAgreedTo(t *testing.T) {
	f := verifiedMention(t)
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	body := opening("placement", "other")
	body["remedy"] = "none"
	f.says(f.payer, body)
	if code, reply := f.send(f.publisher, "0.3", "dispute", f.id, map[string]any{"action": "respond", "remedy": "void"}); code != http.StatusOK {
		t.Fatalf("answer: %d %v", code, reply)
	}
	if sent := f.inboxText(f.payer); strings.Contains(sent, "void") {
		t.Fatalf("the payer was sent what the publisher's agent suggests: %s", sent)
	}
	if seen := f.last(f.payer); seen["way_out"] != "none" || len(seen["agreed_by"].([]any)) != 1 {
		t.Fatalf("the proposal is gone: %v", seen)
	} else if seen["suggested"] != nil {
		t.Fatalf("the payer sees what the publisher's agent suggests: %v", seen)
	}
	if seen := f.last(f.publisher); seen["suggested"] != "void" {
		t.Fatalf("the publisher does not see what its agent suggests: %v", seen)
	}
	if _, body := f.owner(f.publisher, http.MethodGet, "/deals", nil); len(body["deals"].([]any)[0].(map[string]any)["disputes"].([]any)) != 1 {
		t.Fatalf("the list of deals leaves the dispute out: %v", body)
	}
	f.says(f.publisher, map[string]any{"action": "respond", "remedy": "none"})
	f.ended("settled")
}

func TestAnOwnerIsToldWhatCanBeDisputed(t *testing.T) {
	f := verifiedMention(t)
	claims := func() []any {
		_, body := f.owner(f.payer, http.MethodGet, "/deals/"+f.id, nil)
		all, _ := body["deal"].(map[string]any)["claims"].(map[string]any)["placement"].([]any)
		return all
	}
	if !slices.Contains(claims(), any("content_mismatch")) {
		t.Fatalf("a new dispute is missing: %v", claims())
	}
	f.says(f.payer, opening("placement", "content_mismatch"))
	if len(claims()) != 0 {
		t.Fatalf("the same part can be disputed twice: %v", claims())
	}
	f.later(days(14))
	f.sweep()
	f.ended("not_settled")
	if slices.Contains(claims(), any("content_mismatch")) {
		t.Fatalf("the same dispute can be opened again: %v", claims())
	}
}

func TestADisputeActStaysWithTheMemberItWasOpenedFor(t *testing.T) {
	f := verifiedMention(t)
	if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/dispute?owner="+f.publisher.owner, opening("placement", "other")); code != http.StatusNotFound {
		t.Fatalf("acted for another member: %d", code)
	}
}

func TestALateReviewIsStillCorrected(t *testing.T) {
	f := removedMention(t)
	id := f.ended("checked")["id"]
	f.later(days(28))
	if code, body := f.review(f.publisher, id, map[string]any{"reason": "It was there."}); code != http.StatusOK {
		t.Fatalf("ask: %d %v", code, body)
	}
	f.says(f.payer, opening("placement", "other"))
	f.says(f.payer, map[string]any{"action": "withdraw"})
	f.later(days(5))
	f.answers(true)
	f.wants("active", "verified", "held")
}

func TestSomethingNewCanBeDisputedAgain(t *testing.T) {
	f := verifiedMention(t)
	f.says(f.payer, opening("placement", "not_done"))
	f.sweep()
	f.ended("checked")
	f.later(days(1))
	f.refuses(f.payer, http.StatusConflict, opening("placement", "not_done"))
	f.later(days(6))
	f.says(f.payer, opening("placement", "not_done"))
}

func TestAPaymentThatArrivesLateSettlesItsRow(t *testing.T) {
	f := setupDispute(t, newsletterTerms(t))
	f.report(f.id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/confirm", map[string]any{"obligation": "placement", "ran": true}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	payout := f.payment(f.publisher, f.id)
	f.says(f.publisher, opening("payment", "not_paid"))
	f.later(days(14))
	f.sweep()
	f.ended("not_settled")
	unsettled := func() any { return obligationRow(t, f.db, f.id, "payment")["unsettled"] }
	if unsettled() != true {
		t.Fatal("the payment is not shown as not settled")
	}
	if payout["state"] == "payable" {
		f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/payouts/"+payout["id"].(string), map[string]any{"answer": "sent"})
	}
	if code, body := f.owner(f.publisher, http.MethodPost, "/deals/"+f.id+"/payouts/"+payout["id"].(string), map[string]any{"answer": "confirm"}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	if unsettled() != nil {
		t.Fatal("a paid payment still reads as not settled")
	}
}

func TestARemovedCardStaysRemoved(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.mention(id)
	empty := func(on bool) {
		if code, body := f.owner(f.payer, http.MethodPut, "/slots/"+f.slot, map[string]any{"empty": on}); code != http.StatusOK {
			t.Fatalf("empty %v: %d %v", on, code, body)
		}
	}
	empty(true)
	f.later(25 * time.Hour)
	f.sweep()
	f.later(days(7))
	f.sweep()
	empty(false)
	if card := f.card(); card != nil {
		f.see()
	}
	if row := obligationRow(t, f.db, id, "first"); row["state"] != "failed" || row["over"] != true {
		t.Fatalf("row %v", row)
	}
}

func TestTheMigrationGivesEveryLostMentionItsRepairTime(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "UTC", "086_pause_on_disconnect.sql")
	defer cleanup()
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, `
WITH o AS (INSERT INTO owners(issuer, subject, email, name) VALUES ('test', 'old deal', 'old-deal@example.com', 'Old') RETURNING id)
INSERT INTO orp_deals(id, acceptor_owner, offerer_party, acceptor_party, terms, terms_hash, state, updated_at, created_at, obligations)
SELECT 'deal_old', id, 'orp:h/a', 'orp:h/b', '{}', 'x', 'disputed', NOW(), NOW(),
  '[{"id":"one","state":"failed"},{"id":"two","state":"failed"},{"id":"three","state":"verified"}]' FROM o`); err != nil {
		t.Fatal(err)
	}
	for _, obligation := range []string{"three", "one", "two"} {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message)
SELECT id, jsonb_build_object('type','dispute','deal','deal_old','from','orp:h/host','body',
  jsonb_build_object('action','open','obligation',$1::text,'claim','removed_early')) FROM owners LIMIT 1`, obligation); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(ctx, readMigration(t, "087_disputes.sql")); err != nil {
		t.Fatal(err)
	}
	var repairing int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM orp_disputes WHERE deal_id='deal_old' AND repair_by IS NOT NULL`).Scan(&repairing); err != nil {
		t.Fatal(err)
	}
	if repairing != 2 {
		t.Fatalf("%d repairs, want 2", repairing)
	}
}
