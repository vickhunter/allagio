package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/orp"
)

func newsletterTerms(t *testing.T) map[string]any {
	t.Helper()
	amount := int64(1500)
	terms, _, _, problem, bad := orp.BuildDirectedPlacementDraft(orp.DirectedPlacementDraftInput{
		Title: "A mention in a newsletter", SpaceKind: "newsletter.issue", AmountMinor: &amount, Currency: "USD", Per: "deal",
	})
	if bad {
		t.Fatalf("draft: %v", problem)
	}
	return terms
}

func (f *permissionFixture) runningDeal(terms map[string]any) string {
	f.t.Helper()
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": usd(2000)})
	code, body := f.propose(terms)
	if code != http.StatusOK {
		f.t.Fatalf("propose: %d %v", code, body)
	}
	id, _ := body["deal"].(string)
	hash, _ := docBody(f.t, body)["terms_hash"].(string)
	f.accept(id, hash)
	if code := f.activate(f.payer, id); code != http.StatusOK {
		f.t.Fatalf("activate: %d", code)
	}
	return id
}

func (f *permissionFixture) report(id string, body map[string]any) {
	f.t.Helper()
	body["obligation"] = "placement"
	if code, reply := f.send(f.publisher, "0.3", "execute", id, body); code != http.StatusOK {
		f.t.Fatalf("report: %d %v", code, reply)
	}
}

func (f *permissionFixture) confirmation(p party04, id string) map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/deals/"+id, nil)
	if code != http.StatusOK {
		f.t.Fatalf("deal: %d %v", code, body)
	}
	waiting, _ := body["deal"].(map[string]any)["confirm"].([]any)
	if len(waiting) == 0 {
		return nil
	}
	return waiting[0].(map[string]any)
}

func TestSponsorIsAskedToConfirm(t *testing.T) {
	f := setupPermissions(t)
	asked := make(chan map[string]any, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var event map[string]any
		_ = json.NewDecoder(r.Body).Decode(&event)
		if event["type"] == "deal.confirm" {
			asked <- event
		}
	}))
	defer srv.Close()
	if err := f.db.SetOwnerNotify(context.Background(), f.payer.owner, srv.URL, "secret"); err != nil {
		t.Fatal(err)
	}
	id := f.runningDeal(newsletterTerms(t))
	if f.confirmation(f.payer, id) != nil {
		t.Fatal("asked before the publisher reported anything")
	}

	f.report(id, map[string]any{})
	select {
	case event := <-asked:
		if event["deal"] != id || event["obligation"] != "placement" {
			t.Fatalf("event %v", event)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sponsor was not told")
	}
	mine, theirs := f.confirmation(f.payer, id), f.confirmation(f.publisher, id)
	if mine["yours"] != true || theirs["yours"] != false {
		t.Fatalf("payer sees %v, publisher sees %v", mine, theirs)
	}
	by, err := time.Parse(time.RFC3339, mine["by"].(string))
	if left := time.Until(by); err != nil || left < 6*24*time.Hour || left > confirmWindow {
		t.Fatalf("confirm by %v", mine["by"])
	}
	f.report(id, map[string]any{})
	if again := f.confirmation(f.payer, id); again["by"] != mine["by"] {
		t.Fatalf("reporting twice moved the date from %v to %v", mine["by"], again["by"])
	}
	if text := f.inboxText(f.payer); strings.Contains(text, "confirm_by") {
		t.Fatal("confirm_by is not part of the protocol")
	}

	answer := map[string]any{"obligation": "placement", "ran": true}
	if code, _ := f.owner(f.publisher, http.MethodPost, "/deals/"+id+"/confirm", answer); code != http.StatusNotFound {
		t.Fatalf("the publisher confirmed its own work: %d", code)
	}
	if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement"}); code != http.StatusBadRequest {
		t.Fatalf("no answer was taken as one: %d", code)
	}
	code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", answer)
	if code != http.StatusOK || body["deal"].(map[string]any)["confirm"] != nil {
		t.Fatalf("confirm: %d %v", code, body)
	}
	row := obligationRow(t, f.db, id, "placement")
	if row["state"] != "verified" || row["method"] != "attestation" || row["attester"] != f.payer.party {
		t.Fatalf("row %v", row)
	}
	if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", answer); code != http.StatusConflict {
		t.Fatalf("answered twice: %d", code)
	}
	receipt := lastReceipt(t, f.r.(*gin.Engine), f.publisher.token)
	if result := docBody(t, receipt); receipt["from"] != f.payer.party || result["method"] != "attestation" || result["result"] != "verified" {
		t.Fatalf("receipt %v", receipt)
	}
	inboxMessages(t, f.r, f.publisher.token)
	var payouts int
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orp_payouts WHERE deal_id=$1`, id).Scan(&payouts); err != nil || payouts != 1 {
		t.Fatalf("payouts %d %v", payouts, err)
	}
	page := httptest.NewRecorder()
	f.r.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/orp/proof/"+id, nil))
	if strings.Contains(page.Body.String(), "tracked link is verified") {
		t.Fatal("a sponsor's word was shown as a check by Allagio")
	}
}

func TestSponsorSaysItDidNotRun(t *testing.T) {
	f := setupPermissions(t)
	id := f.runningDeal(newsletterTerms(t))
	for _, ran := range []bool{true, false} {
		if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": ran}); code != http.StatusConflict {
			t.Fatalf("answered before anything was reported: %d", code)
		}
	}
	if code, _ := f.send(f.payer, "0.3", "receipt", id, map[string]any{"obligation": "placement", "result": "failed", "method": "attestation", "at": f.stamp().Format(time.RFC3339)}); code != http.StatusConflict {
		t.Fatalf("denied before anything was reported: %d", code)
	}
	f.report(id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": false}); code != http.StatusOK {
		t.Fatalf("answer: %d %v", code, body)
	}
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "failed" || row["method"] != "attestation" {
		t.Fatalf("row %v", row)
	}
	if code, body := f.send(f.publisher, "0.3", "dispute", id, map[string]any{"action": "open", "obligation": "placement", "claim": "bad_receipt", "statement": "It ran on Friday."}); code != http.StatusOK {
		t.Fatalf("dispute: %d %v", code, body)
	}
}

func TestSilenceIsNotAConfirmation(t *testing.T) {
	f := setupPermissions(t)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{})
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_deals SET obligations=jsonb_set(obligations, '{0,confirm_by}', '"2020-01-01T00:00:00Z"') WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "claimed" {
		t.Fatalf("row %v", row)
	}
	if waiting := f.confirmation(f.publisher, id); waiting["by"] != "2020-01-01T00:00:00Z" {
		t.Fatalf("the publisher does not see that nobody answered: %v", waiting)
	}
	if code, body := f.send(f.publisher, "0.3", "dispute", id, map[string]any{"action": "open", "obligation": "placement", "claim": "other", "statement": "They did not confirm it."}); code != http.StatusOK {
		t.Fatalf("dispute: %d %v", code, body)
	}
	if f.confirmation(f.payer, id) == nil {
		t.Fatal("the sponsor can no longer answer")
	}
}

func TestOnlyThePublicPageDecidesWhenItCanBeOpened(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.Deals.FetchProof = staticFetch("<p>Nothing here</p>", http.StatusOK, true)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{"proof_url": "https://news.example/issue"})
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "failed" || row["method"] != "proof_url" {
		t.Fatalf("row %v", row)
	}
	if f.confirmation(f.payer, id) != nil {
		t.Fatal("asked the sponsor about a page Allagio could read")
	}
}

func TestOrdinaryPlacementsAskNobody(t *testing.T) {
	f := setupPermissions(t)
	terms := newsletterTerms(t)
	terms["obligations"].([]any)[0].(map[string]any)["proof"] = []any{"link"}
	id := f.runningDeal(terms)
	f.report(id, map[string]any{})
	if f.confirmation(f.payer, id) != nil {
		t.Fatal("asked although the terms do not allow it")
	}
}

func TestDraftsLetTheSponsorConfirmWhereThePublicCannotLook(t *testing.T) {
	for kind, want := range map[string][]any{
		"newsletter.issue": {"link", "proof_url", "attestation"},
		"social.post":      {"link", "platform_check", "attestation"},
		"web.article":      {"link"},
		"":                 {"link"},
	} {
		amount := int64(1500)
		terms, _, _, problem, bad := orp.BuildDirectedPlacementDraft(orp.DirectedPlacementDraftInput{Title: "A mention", SpaceKind: kind, AmountMinor: &amount, Currency: "USD"})
		if bad {
			t.Fatalf("%s: %v", kind, problem)
		}
		if got := terms["obligations"].([]any)[0].(map[string]any)["proof"].([]any); !slices.Equal(got, want) {
			t.Errorf("%q: proof %v, want %v", kind, got, want)
		}
	}
}

func TestAPublisherIsWarnedBeforeAcceptingWorkOnlyTheSponsorCanConfirm(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask"}})
	code, body := f.propose(newsletterTerms(t))
	if code != http.StatusOK {
		t.Fatalf("propose: %d %v", code, body)
	}
	if body["ext"] != nil {
		t.Fatalf("the sponsor got the publisher's warning: %v", body["ext"])
	}
	id, _ := body["deal"].(string)
	hash, _ := docBody(t, body)["terms_hash"].(string)
	read := func() string {
		_, doc := f.send(f.publisher, "0.3", "accept", id, map[string]any{"terms_hash": hash})
		ext, _ := doc["ext"].(map[string]any)
		return str(ext[warningExt])
	}
	if text := read(); !strings.Contains(text, "only the other side can confirm") || !strings.Contains(text, "10 visits by different people") {
		t.Fatalf("warning %q", text)
	}
	if asked := f.approvals(f.publisher); len(asked) != 1 || !strings.Contains(str(asked[0]["warning"]), "within 7 days") {
		t.Fatalf("approvals %v", asked)
	}
}

func TestVisitsProveAMentionTheSponsorDenied(t *testing.T) {
	f := setupPermissions(t)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": false}); code != http.StatusOK {
		t.Fatalf("answer: %d %v", code, body)
	}
	deal, _, err := f.db.GetORPDeal(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	f.hosted.Deals.Now = func() time.Time { return clock }
	visit := func(address string) {
		clock = clock.Add(time.Minute)
		req := httptest.NewRequest(http.MethodGet, "/go/"+trackingEntry(deal, "placement").Token, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/17.0 Safari/605.1.15")
		req.RemoteAddr = address + ":1234"
		f.r.ServeHTTP(httptest.NewRecorder(), req)
	}
	for i := range 12 {
		visit(fmt.Sprintf("198.51.100.%d", i+1))
	}
	for i := range 8 {
		visit(fmt.Sprintf("203.0.%d.1", i+1))
	}
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "failed" {
		t.Fatalf("nine visitors were enough: %v", row)
	}
	visit("203.0.100.1")
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "verified" || row["method"] != nil || row["attester"] != nil {
		t.Fatalf("row %v", row)
	}
}

func TestSponsorIsAskedWhenAPlatformHidesTheLink(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.Deals.FetchProof = staticFetch(`{"html":"<p>Look at this https://t.co/abc</p>"}`, http.StatusOK, true)
	terms := newsletterTerms(t)
	terms["obligations"].([]any)[0].(map[string]any)["proof"] = []any{"link", "platform_check", "attestation"}
	id := f.runningDeal(terms)
	f.report(id, map[string]any{"proof_url": "https://x.com/someone/status/123"})
	if row := obligationRow(t, f.db, id, "placement"); row["state"] != "claimed" || row["url"] != "https://x.com/someone/status/123" {
		t.Fatalf("row %v", row)
	}
	if asked := f.confirmation(f.payer, id); asked["yours"] != true {
		t.Fatalf("the sponsor was not asked: %v", asked)
	}
}

func TestDealsToConfirmComeFirst(t *testing.T) {
	f := setupPermissions(t)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{})
	f.runningDeal(newsletterTerms(t))
	deals, err := f.db.ListOwnerORPDeals(context.Background(), f.payer.owner, 1)
	if err != nil || len(deals) != 1 || deals[0].ID != id {
		t.Fatalf("deals %v %v", deals, err)
	}
	if code, _ := f.owner(f.payer, http.MethodGet, "/deals/"+id+"?owner="+f.publisher.owner, nil); code != http.StatusNotFound {
		t.Fatalf("read a deal as someone else: %d", code)
	}
}

func (f *permissionFixture) payment(p party04, id string) map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/deals/"+id, nil)
	if code != http.StatusOK {
		f.t.Fatalf("deal: %d %v", code, body)
	}
	payouts, _ := body["deal"].(map[string]any)["payouts"].([]any)
	if len(payouts) != 1 {
		f.t.Fatalf("payouts %v", payouts)
	}
	return payouts[0].(map[string]any)
}

func TestBothSidesFollowThePaymentOnTheDeal(t *testing.T) {
	f := setupPermissions(t)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{})
	code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": true})
	if code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	row := body["deal"].(map[string]any)["obligations"].([]any)[0].(map[string]any)
	if row["reported_at"] == nil || row["answered_at"] == nil || row["answered_by_you"] != true {
		t.Fatalf("the record has no dates: %v", row)
	}
	due := f.payment(f.payer, id)
	if due["state"] != "payable" || due["pays"] != true || due["amount"].(map[string]any)["amount_minor"] != float64(1500) {
		t.Fatalf("payment %v", due)
	}
	path := "/deals/" + id + "/payouts/" + due["id"].(string)
	for _, step := range []struct {
		name   string
		by     party04
		path   string
		answer string
		code   int
		state  string
	}{
		{"it arrived before it was sent", f.publisher, path, "confirm", http.StatusConflict, "payable"},
		{"the payee says it was sent", f.publisher, path, "sent", http.StatusNotFound, "payable"},
		{"no such answer", f.payer, path, "paid", http.StatusBadRequest, "payable"},
		{"a payment of another deal", f.payer, "/deals/deal_other/payouts/" + due["id"].(string), "sent", http.StatusNotFound, "payable"},
		{"the payer sent it", f.payer, path, "sent", http.StatusOK, "sent"},
		{"sent twice", f.payer, path, "sent", http.StatusConflict, "sent"},
		{"the payer says it arrived", f.payer, path, "confirm", http.StatusNotFound, "sent"},
		{"not here yet", f.publisher, path, "not_received", http.StatusOK, "sent"},
		{"it arrived", f.publisher, path, "confirm", http.StatusOK, "paid"},
	} {
		if code, body := f.owner(step.by, http.MethodPost, step.path, map[string]any{"answer": step.answer}); code != step.code {
			t.Fatalf("%s: %d %v", step.name, code, body)
		}
		payment := f.payment(f.publisher, id)
		if payment["state"] != step.state || payment["pays"] != false || (payment["not_arrived"] == true) != (step.answer == "not_received") {
			t.Fatalf("%s: %v", step.name, payment)
		}
	}
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_payouts SET state='reversed' WHERE deal_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, body := f.owner(f.payer, http.MethodGet, "/deals/"+id, nil); body["deal"].(map[string]any)["payouts"] != nil {
		t.Fatal("a cancelled payment is still shown")
	}
}

func TestAPaymentByTransactionSaysWhereToSendIt(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	if err := f.db.SetORPPayoutWallet(ctx, f.publisher.owner, "eip155:8453", chainTestWallet); err != nil {
		t.Fatal(err)
	}
	terms := newsletterTerms(t)
	for _, raw := range terms["obligations"].([]any) {
		if obligation := raw.(map[string]any); obligation["action"] == "pay" {
			obligation["rail"] = "usdc.base"
		}
	}
	id := f.runningDeal(terms)
	f.report(id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": true}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	due := f.payment(f.payer, id)
	payTo, _ := due["pay_to"].([]any)
	if due["needs_transaction"] != true || due["waits_for_you"] != true || len(payTo) != 1 || f.payment(f.publisher, id)["pay_to"] != nil {
		t.Fatalf("payment %v", due)
	}
	path := "/deals/" + id + "/payouts/" + due["id"].(string)
	if code, _ := f.owner(f.payer, http.MethodPost, path, map[string]any{"answer": "sent"}); code != http.StatusBadRequest {
		t.Fatalf("sent without a transaction: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, path, map[string]any{"answer": "sent", "ref": chainTestTx}); code != http.StatusOK {
		t.Fatalf("sent: %d %v", code, body)
	}
}
