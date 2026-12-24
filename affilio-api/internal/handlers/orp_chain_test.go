package handlers

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"affilio-api/internal/chainpay"
	"affilio-api/internal/database"
	"affilio-api/internal/entry"
)

const (
	chainTestTx     = "0x2222222222222222222222222222222222222222222222222222222222222222"
	chainTestWallet = "0x00000000000000000000000000000000000000Ab"
)

// fakeBaseRPC is a Base Sepolia JSON-RPC that knows one USDC transfer.
type fakeBaseRPC struct {
	mu    sync.Mutex
	to    string
	units int64
	head  int64
}

func (f *fakeBaseRPC) setHead(n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.head = n
}

func (f *fakeBaseRPC) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var req struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "eth_getTransactionReceipt":
			if len(req.Params) == 1 && req.Params[0] == chainTestTx {
				result = map[string]any{
					"status":      "0x1",
					"blockNumber": "0x64",
					"logs": []any{map[string]any{
						"address": chainpay.Networks["eip155:84532"].Token,
						"topics": []any{
							"0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef",
							"0x000000000000000000000000" + strings.Repeat("b", 40),
							"0x000000000000000000000000" + strings.ToLower(strings.TrimPrefix(f.to, "0x")),
						},
						"data": "0x" + big.NewInt(f.units).Text(16),
					}},
				}
			}
		case "eth_blockNumber":
			result = "0x" + big.NewInt(f.head).Text(16)
		case "eth_getBlockByNumber":
			result = map[string]any{"timestamp": "0x" + big.NewInt(time.Now().Unix()).Text(16)}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func chainTerms() map[string]any {
	terms := paidTerms("")
	obligations := terms["obligations"].([]any)
	pay := obligations[1].(map[string]any)
	pay["rail"] = "usdc.base-sepolia"
	pay["amount"] = map[string]any{"amount_minor": 1500, "currency": "USD"}
	return terms
}

func chainDeal(t *testing.T, r http.Handler, makerToken, maker, pubToken, publisher, suffix string) string {
	t.Helper()
	offer := orpEnvelope("offer", "m_chain_offer_"+suffix, maker, map[string]any{"terms": chainTerms()})
	offer["to"] = publisher
	rec, body := postJSON(t, r, http.MethodPost, "/orp", offer, bearerHeader(makerToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("offer %d %s", rec.Code, rec.Body.String())
	}
	dealID, _ := body["deal"].(string)
	termsHash, _ := body["body"].(map[string]any)["terms_hash"].(string)
	acc := orpEnvelope("accept", "m_chain_accept_"+suffix, publisher, map[string]any{"terms_hash": termsHash})
	acc["deal"] = dealID
	if rec, _ := postJSON(t, r, http.MethodPost, "/orp", acc, bearerHeader(pubToken)); rec.Code != http.StatusOK {
		t.Fatalf("accept %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := postJSON(t, r, http.MethodPost, "/orp/deals/"+dealID+"/activate", nil, bearerHeader(makerToken)); rec.Code != http.StatusOK {
		t.Fatalf("activate %d %s", rec.Code, rec.Body.String())
	}
	clickForDeal(t, r, dealID, makerToken)
	return dealID
}

func TestORPChainPayoutVerifiedOnChain(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	rpc := &fakeBaseRPC{to: chainTestWallet, units: 15_000_000, head: 0x64}
	srv := rpc.serve(t)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, ClaimsCheck: "off-local", TokenLimiter: NewIPRateLimiter(8, time.Minute)}
	r := mountORP(entry, &ORPHost{Entry: entry, Chain: &chainpay.Verifier{RPC: map[string]string{"eip155:84532": srv.URL}, Confirmations: 3}})
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	ctx := context.Background()
	// auto would release a manual rail; a chain rail still waits for the ref.
	if err := db.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "auto"}); err != nil {
		t.Fatal(err)
	}

	letAgentCommit(t, db, ownerOfParty(maker))
	letAgentCommit(t, db, ownerOfParty(publisher))
	chainDeal(t, r, makerToken, maker, pubToken, publisher, "1")
	record := lastPayoutRecord(t, inboxMessages(t, r, pubToken))
	payoutID, _ := record["payout"].(string)
	if record["state"] != "payable" || record["rail"] != "usdc.base-sepolia" {
		t.Fatalf("payout record %v", record)
	}

	rec, doc := postJSON(t, r, http.MethodGet, "/orp/payouts/"+payoutID, nil, bearerHeader(makerToken))
	if rec.Code != http.StatusOK || len(doc["pay_to"].([]any)) != 0 {
		t.Fatalf("no wallet yet %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "no wallet") {
		t.Fatalf("send without payee wallet %d %s", rec.Code, rec.Body.String())
	}

	if err := db.SetORPPayoutWallet(ctx, ownerOfParty(publisher), "eip155:84532", chainTestWallet); err != nil {
		t.Fatal(err)
	}
	rec, doc = postJSON(t, r, http.MethodGet, "/orp/payouts/"+payoutID, nil, bearerHeader(makerToken))
	payTo, _ := doc["pay_to"].([]any)
	if rec.Code != http.StatusOK || len(payTo) != 1 {
		t.Fatalf("pay_to %d %s", rec.Code, rec.Body.String())
	}
	target := payTo[0].(map[string]any)
	if target["address"] != chainTestWallet || target["amount_units"] != "15000000" || target["network"] != "eip155:84532" {
		t.Fatalf("pay_to target %v", target)
	}
	rec, doc = postJSON(t, r, http.MethodGet, "/orp/payouts/"+payoutID, nil, bearerHeader(pubToken))
	if _, present := doc["pay_to"]; rec.Code != http.StatusOK || present {
		t.Fatalf("payee must not get pay_to %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), chainTestWallet) {
		t.Fatal("payout record leaked the wallet")
	}

	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(pubToken))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("payee send %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": "0x1234"}, bearerHeader(makerToken))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad ref %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{}, bearerHeader(makerToken))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing ref %d %s", rec.Code, rec.Body.String())
	}

	// One block deep: sent, still confirming.
	rec, doc = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("send %d %s", rec.Code, rec.Body.String())
	}
	sent := doc["record"].(map[string]any)["body"].(map[string]any)
	chain := doc["chain"].(map[string]any)
	if sent["state"] != "sent" || sent["ref"] != chainTestTx || chain["status"] != "pending" || chain["reason"] != "confirming" || chain["tx"] != "eip155:84532:"+chainTestTx {
		t.Fatalf("sent doc %s", rec.Body.String())
	}

	// A wallet change after the ref does not fail the transfer already made.
	if err := db.SetORPPayoutWallet(ctx, ownerOfParty(publisher), "eip155:84532", "0x"+strings.Repeat("d", 40)); err != nil {
		t.Fatal(err)
	}

	// Deep enough: the transfer is verified, and the payout waits for the payee.
	rpc.setHead(0x64 + 5)
	rec, doc = postJSON(t, r, http.MethodGet, "/orp/payouts/"+payoutID, nil, bearerHeader(pubToken))
	verified := doc["record"].(map[string]any)["body"].(map[string]any)
	if rec.Code != http.StatusOK || verified["state"] != "sent" || doc["chain"].(map[string]any)["status"] != "verified" {
		t.Fatalf("verified doc %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusConflict {
		t.Fatalf("send after verified %d %s", rec.Code, rec.Body.String())
	}

	// A second payout can name the same transaction until the payee confirms one.
	chainDeal(t, r, makerToken, maker, pubToken, publisher, "2")
	second := lastPayoutRecord(t, inboxMessages(t, r, pubToken))
	secondID, _ := second["payout"].(string)
	if secondID == payoutID || second["state"] != "payable" {
		t.Fatalf("second payout %v", second)
	}
	if err := db.SetORPPayoutWallet(ctx, ownerOfParty(publisher), "eip155:84532", chainTestWallet); err != nil {
		t.Fatal(err)
	}
	rec, doc = postJSON(t, r, http.MethodPost, "/orp/payouts/"+secondID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusOK || doc["chain"].(map[string]any)["status"] != "verified" {
		t.Fatalf("second ref %d %s", rec.Code, rec.Body.String())
	}

	if state := answerPayout(t, db, r, payoutID, publisher, pubToken, "confirm"); state != "paid" {
		t.Fatalf("confirmed payout %s", state)
	}
	for _, token := range []string{pubToken, makerToken} {
		messages := inboxMessages(t, r, token)
		if lost := lastPayoutRecord(t, messages); lost["payout"] != secondID || lost["state"] != "sent" {
			t.Fatalf("inbox record of the payout that lost the transaction %v", lost)
		}
		paid := lastPayoutRecord(t, messages[:len(messages)-1])
		if paid["payout"] != payoutID || paid["state"] != "paid" || paid["ref"] != chainTestTx {
			t.Fatalf("inbox paid record %v", paid)
		}
	}
	rec, doc = postJSON(t, r, http.MethodGet, "/orp/payouts/"+secondID, nil, bearerHeader(makerToken))
	chain = doc["chain"].(map[string]any)
	if rec.Code != http.StatusOK || chain["status"] != "mismatch" || chain["reason"] != "tx_used" {
		t.Fatalf("second payout after the first is paid %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/payouts/"+secondID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already settles") {
		t.Fatalf("reused tx %d %s", rec.Code, rec.Body.String())
	}
}

func answerPayout(t *testing.T, db *database.DB, r http.Handler, payoutID, party, token, answer string) string {
	t.Helper()
	p, found, err := db.GetORPPayout(context.Background(), payoutID)
	if err != nil || !found {
		t.Fatalf("payout %s %v %v", payoutID, found, err)
	}
	msg := orpEnvelope("payout", "m_"+answer+"_"+payoutID, party, map[string]any{"payout": payoutID, "answer": answer})
	msg["deal"] = p.DealID
	rec, body := postJSON(t, r, http.MethodPost, "/orp", msg, bearerHeader(token))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %d %s", answer, rec.Code, rec.Body.String())
	}
	state, _ := body["body"].(map[string]any)["state"].(string)
	return state
}

func TestPayeeAnswersChainPayoutOnSettingsPage(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	r.POST("/owner/orp-payouts/:id/answer", h.RequireOwnerSession, h.AnswerORPPayout)
	payer, payerCookie := testOwnerSession(t, h, "chain-payer", "chain-payer@example.com")
	payee, payeeCookie := testOwnerSession(t, h, "chain-payee", "chain-payee@example.com")
	ctx := context.Background()
	chainTx := "eip155:84532:" + chainTestTx
	stranger, _ := testOwnerSession(t, h, "chain-stranger", "chain-stranger@example.com")
	for id, payeeID := range map[string]string{"po_taken": payee.ID, "po_real": payee.ID, "po_stranger": stranger.ID} {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO orp_payouts(id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party,
	state, amount_minor, currency, rail, basis, ref, chain_tx, chain_status, chain_checked_at)
	VALUES($1, $1, 'pay', $2, 'payer', $3, 'payee', 'sent', 1500, 'USD', 'usdc.base-sepolia', 'receipt', $4, $5, 'verified', now())`,
			id, payer.ID, payeeID, chainTestTx, chainTx); err != nil {
			t.Fatal(err)
		}
	}
	ref := chainTestTx
	answer := func(cookie *http.Cookie, csrf, id, value string) int {
		return ownerForm(t, h, r, cookie, "/owner/orp-payouts/"+id+"/answer", url.Values{"csrf": {csrf}, "answer": {value}, "ref": {ref}}).Code
	}
	for _, view := range []struct {
		cookie *http.Cookie
		asks   bool
	}{{payeeCookie, true}, {payerCookie, false}} {
		req := httptest.NewRequest(http.MethodGet, "/owner/settings", nil)
		req.AddCookie(view.cookie)
		page := httptest.NewRecorder()
		r.ServeHTTP(page, req)
		if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "/owner/orp-payouts/po_real/answer") != view.asks {
			t.Fatalf("settings page %d, asks %v", page.Code, view.asks)
		}
	}
	if code := answer(payerCookie, payer.CSRF, "po_real", "confirm"); code != http.StatusNotFound {
		t.Fatalf("payer answer %d", code)
	}
	if code := answer(payeeCookie, payee.CSRF, "po_real", "maybe"); code != http.StatusBadRequest {
		t.Fatalf("unknown answer %d", code)
	}
	ref = "0x" + strings.Repeat("9", 64)
	if code := answer(payeeCookie, payee.CSRF, "po_real", "confirm"); code != http.StatusConflict {
		t.Fatalf("answer about a replaced ref %d", code)
	}
	ref = chainTestTx
	if code := answer(payeeCookie, payee.CSRF, "po_taken", "not_received"); code != http.StatusSeeOther {
		t.Fatalf("not received %d", code)
	}
	taken, _, err := db.GetORPPayout(ctx, "po_taken")
	if err != nil || taken.State != "sent" || taken.ChainStatus != "verified" || taken.Answer != "not_received" {
		t.Fatalf("refused payout %+v %v", taken, err)
	}
	if updated, err := db.AnswerORPPayout(ctx, "po_stranger", chainTestTx, "confirm", time.Now()); err != nil || len(updated) != 1 {
		t.Fatalf("another payee's confirm changed %+v %v", updated, err)
	}
	if code := answer(payeeCookie, payee.CSRF, "po_real", "confirm"); code != http.StatusSeeOther {
		t.Fatalf("confirm %d", code)
	}
	paid, _, err := db.GetORPPayout(ctx, "po_real")
	if err != nil || paid.State != "paid" {
		t.Fatalf("confirmed payout %+v %v", paid, err)
	}
	if code := answer(payeeCookie, payee.CSRF, "po_real", "not_received"); code != http.StatusConflict {
		t.Fatalf("answer after paid %d", code)
	}
	if err := db.SetORPPayoutWallet(ctx, payee.ID, "eip155:84532", chainTestWallet); err != nil {
		t.Fatal(err)
	}
	if _, _, message, err := refProblem(ctx, db, taken, chainTestTx); err != nil || !strings.Contains(message, "did not receive") {
		t.Fatalf("refused ref sent again: %q %v", message, err)
	}
	other := "0x" + strings.Repeat("4", 64)
	if _, ok, err := db.RecordORPPayoutRef(ctx, "po_taken", other, "eip155:84532:"+other, chainTestWallet, time.Now()); err != nil || !ok {
		t.Fatalf("new ref %v %v", ok, err)
	}
	ref = other
	if code := answer(payeeCookie, payee.CSRF, "po_taken", "confirm"); code != http.StatusSeeOther {
		t.Fatalf("confirm before the chain read %d", code)
	}
	open, err := db.ListORPChainOpen(ctx, payee.ID, 10)
	if err != nil || len(open) != 1 || open[0].ID != "po_taken" {
		t.Fatalf("confirmed payout still waits for the chain read: %+v %v", open, err)
	}
	read, ok, err := db.SetORPPayoutChain(ctx, "po_taken", "eip155:84532:"+other, "verified", "", time.Now())
	if err != nil || !ok || read.State != "paid" || read.ChainStatus != "verified" {
		t.Fatalf("read after confirm %+v %v %v", read, ok, err)
	}
}

func TestORPChainPayoutMismatchTakesNewRef(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	rpc := &fakeBaseRPC{to: chainTestWallet, units: 1_000_000, head: 0x64 + 5}
	srv := rpc.serve(t)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, ClaimsCheck: "off-local", TokenLimiter: NewIPRateLimiter(8, time.Minute)}
	host := &ORPHost{Entry: entry, Chain: &chainpay.Verifier{RPC: map[string]string{"eip155:84532": srv.URL}, Confirmations: 3}}
	r := mountORP(entry, host)
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	ctx := context.Background()
	if err := db.SetORPPayoutWallet(ctx, ownerOfParty(publisher), "eip155:84532", chainTestWallet); err != nil {
		t.Fatal(err)
	}
	letAgentCommit(t, db, ownerOfParty(maker))
	letAgentCommit(t, db, ownerOfParty(publisher))
	chainDeal(t, r, makerToken, maker, pubToken, publisher, "m")
	payoutID, _ := lastPayoutRecord(t, inboxMessages(t, r, pubToken))["payout"].(string)

	if err := db.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "off", PlacementPublish: "auto", List: "auto", Accept: "auto"}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken)); rec.Code != http.StatusForbidden {
		t.Fatalf("payout step off %d %s", rec.Code, rec.Body.String())
	}
	if err := db.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "ask", PlacementPublish: "auto", List: "auto", Accept: "auto"}); err != nil {
		t.Fatal(err)
	}

	rec, doc := postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken))
	if rec.Code != http.StatusOK || doc["chain"].(map[string]any)["status"] != "mismatch" || doc["chain"].(map[string]any)["reason"] != "no_matching_transfer" {
		t.Fatalf("short transfer %d %s", rec.Code, rec.Body.String())
	}
	if n, err := SweepORPChainPayouts(ctx, db, entry.BaseURL, host.Chain, time.Now()); err != nil || n != 0 {
		t.Fatalf("sweep skips mismatch: %d %v", n, err)
	}

	// A ref that settled nothing does not reserve the transaction.
	chainDeal(t, r, makerToken, maker, pubToken, publisher, "m2")
	secondID, _ := lastPayoutRecord(t, inboxMessages(t, r, pubToken))["payout"].(string)
	if rec, _ := postJSON(t, r, http.MethodPost, "/orp/payouts/"+secondID+"/sent", map[string]any{"ref": chainTestTx}, bearerHeader(makerToken)); rec.Code != http.StatusOK {
		t.Fatalf("unverified ref must not reserve the tx %d %s", rec.Code, rec.Body.String())
	}

	// The payer fixes the ref; the payee can still confirm by hand.
	other := "0x" + strings.Repeat("3", 64)
	rec, doc = postJSON(t, r, http.MethodPost, "/orp/payouts/"+payoutID+"/sent", map[string]any{"ref": other}, bearerHeader(makerToken))
	if rec.Code != http.StatusOK || doc["chain"].(map[string]any)["status"] != "pending" || doc["chain"].(map[string]any)["reason"] != "not_found" {
		t.Fatalf("corrected ref %d %s", rec.Code, rec.Body.String())
	}
	answer := orpEnvelope("payout", "m_chain_confirm_1", publisher, map[string]any{"payout": payoutID, "answer": "confirm"})
	first, _, err := db.GetORPPayout(ctx, payoutID)
	if err != nil {
		t.Fatal(err)
	}
	answer["deal"] = first.DealID
	rec, body := postJSON(t, r, http.MethodPost, "/orp", answer, bearerHeader(pubToken))
	if rec.Code != http.StatusOK || body["body"].(map[string]any)["state"] != "paid" {
		t.Fatalf("payee confirm %d %s", rec.Code, rec.Body.String())
	}
	if n, err := SweepORPChainPayouts(ctx, db, entry.BaseURL, host.Chain, time.Now()); err != nil || n != 0 {
		t.Fatalf("sweep after confirm: %d %v", n, err)
	}
	// The ref on a payout the payee confirmed cannot settle another one.
	if rec, _ := postJSON(t, r, http.MethodPost, "/orp/payouts/"+secondID+"/sent", map[string]any{"ref": other}, bearerHeader(makerToken)); rec.Code != http.StatusConflict {
		t.Fatalf("confirmed ref reused %d %s", rec.Code, rec.Body.String())
	}
}

func TestPayoutWalletsForm(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	owner, cookie := testOwnerSession(t, h, "wallet-owner", "wallet-owner@example.com")
	bad := ownerForm(t, h, r, cookie, "/owner/payout-wallets", url.Values{"csrf": {owner.CSRF}, "wallet_eip155:8453": {"not-an-address"}})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad address %d", bad.Code)
	}
	saved := ownerForm(t, h, r, cookie, "/owner/payout-wallets", url.Values{"csrf": {owner.CSRF}, "wallet_eip155:84532": {chainTestWallet}})
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save %d %s", saved.Code, saved.Body.String())
	}
	wallets, err := db.ORPPayoutWallets(context.Background(), owner.ID)
	if err != nil || wallets["eip155:84532"] != chainTestWallet || wallets["eip155:8453"] != "" {
		t.Fatalf("wallets %v %v", wallets, err)
	}
	req := httptest.NewRequest(http.MethodGet, "/owner/settings", nil)
	req.AddCookie(cookie)
	page := httptest.NewRecorder()
	r.ServeHTTP(page, req)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="payout-wallets"`) || !strings.Contains(page.Body.String(), chainTestWallet) {
		t.Fatalf("settings page %d", page.Code)
	}
	cleared := ownerForm(t, h, r, cookie, "/owner/payout-wallets", url.Values{"csrf": {owner.CSRF}})
	if cleared.Code != http.StatusSeeOther {
		t.Fatalf("clear %d", cleared.Code)
	}
	if wallets, _ := db.ORPPayoutWallets(context.Background(), owner.ID); len(wallets) != 0 {
		t.Fatalf("cleared wallets %v", wallets)
	}
}
