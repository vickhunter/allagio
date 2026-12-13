package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func distinctORPClient(r http.Handler, n byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.RemoteAddr = net.JoinHostPort(net.IPv4(198, 51, 100, n).String(), "1234")
		r.ServeHTTP(w, req)
	})
}

func d200Offer(maker, publisher string) map[string]any {
	terms := paidTerms("")
	terms["obligations"].([]any)[1].(map[string]any)["amount"].(map[string]any)["amount_minor"] = 2500
	msg := orpEnvelope("offer", "m_d200_offer", maker, map[string]any{"terms": terms})
	msg["to"] = publisher
	return msg
}

func requireSelfDeal(t *testing.T, status int, doc map[string]any) {
	t.Helper()
	body, _ := doc["body"].(map[string]any)
	if status != http.StatusConflict || body["code"] != "dev.allagio.self-deal" {
		t.Fatalf("expected self_deal: status=%d body=%v", status, body)
	}
}

func TestSelfDeal_RefusedOnSharedLineage(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	token, maker := joinParty(t, distinctORPClient(r, 1))
	second := distinctORPClient(r, 2)
	rec, mint := postJSON(t, second, http.MethodPost, "/v1/agent-tokens", map[string]any{}, bearerHeader(token))
	publisher, _ := mint["party"].(string)
	if rec.Code != http.StatusCreated || publisher == "" || publisher == maker {
		t.Fatalf("expected a second identity, got status %d", rec.Code)
	}
	ctx := context.Background()
	var lineageMatches, ipMatches bool
	err := entry.DB.Pool.QueryRow(ctx, `
SELECT a.orp_token_lineage=b.orp_token_lineage, a.orp_signup_ip_hash=b.orp_signup_ip_hash
FROM owners a, owners b WHERE a.id=$1 AND b.id=$2`, ownerOfParty(maker), ownerOfParty(publisher)).Scan(&lineageMatches, &ipMatches)
	if err != nil || !lineageMatches || ipMatches {
		t.Fatalf("lineage match=%v address match=%v err=%v", lineageMatches, ipMatches, err)
	}
	rec, doc := postJSON(t, r, http.MethodPost, "/orp", d200Offer(maker, publisher), bearerHeader(token))
	requireSelfDeal(t, rec.Code, doc)
	rec, doc = postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d200_standing", maker, map[string]any{"terms": d199Terms()}), bearerHeader(token))
	if rec.Code != http.StatusOK {
		t.Fatalf("standing offer status=%d", rec.Code)
	}
	offer := doc["body"].(map[string]any)
	if listed, err := entry.DB.ListORPOfferOwner(ctx, ownerOfParty(maker), offer["id"].(string)); err != nil || !listed {
		t.Fatalf("standing offer listed=%v err=%v", listed, err)
	}
	accept := orpEnvelope("accept", "m_d200_standing_accept", publisher, map[string]any{"offer": offer["id"], "terms_hash": offer["terms_hash"]})
	rec, doc = postJSON(t, r, http.MethodPost, "/orp", accept, bearerHeader(mint["access_token"].(string)))
	requireSelfDeal(t, rec.Code, doc)
}

func TestSelfDeal_SharedIPHashRefused(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	token, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	if maker == publisher {
		t.Fatal("expected separate owners")
	}
	ctx := context.Background()
	if _, err := entry.DB.Pool.Exec(ctx, `UPDATE agent_join_tokens SET creator_ip_hash=''`); err != nil {
		t.Fatal(err)
	}
	rec, doc := postJSON(t, r, http.MethodPost, "/orp", d200Offer(maker, publisher), bearerHeader(token))
	requireSelfDeal(t, rec.Code, doc)
	sameOwner := d200Offer(maker, maker)
	sameOwner["id"] = "m_d200_same_owner"
	rec, doc = postJSON(t, r, http.MethodPost, "/orp", sameOwner, bearerHeader(token))
	requireSelfDeal(t, rec.Code, doc)

	// A deal opened before the guard still cannot be accepted or activated.
	dealID := orp.LocalID("deal_")
	terms := d199Terms()
	termsHash := orp.TermsHash(terms)
	_, err := entry.DB.Pool.Exec(ctx, `
INSERT INTO orp_deals(id, offerer_owner, acceptor_owner, offerer_party, acceptor_party, terms, terms_hash, state, obligations, created_at, updated_at)
VALUES($1,$2,$3,$4,$5,$6,$7,'proposed','[]',now(),now())`,
		dealID, ownerOfParty(maker), ownerOfParty(publisher), maker, publisher, rawJSON(terms), termsHash)
	if err != nil {
		t.Fatal(err)
	}
	accept := orpEnvelope("accept", "m_d200_old_accept", publisher, map[string]any{"terms_hash": termsHash})
	accept["deal"] = dealID
	rec, doc = postJSON(t, r, http.MethodPost, "/orp", accept, bearerHeader(pubToken))
	requireSelfDeal(t, rec.Code, doc)

	_, err = entry.DB.Pool.Exec(ctx, `UPDATE orp_deals SET state='awaiting' WHERE id=$1`, dealID)
	if err != nil {
		t.Fatal(err)
	}
	rec, doc = postJSON(t, r, http.MethodPost, "/orp/deals/"+dealID+"/activate", nil, bearerHeader(pubToken))
	requireSelfDeal(t, rec.Code, doc)
}

func TestOwnClickClassifiedTest(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	makerClient := distinctORPClient(r, 1)
	makerToken, maker := joinParty(t, makerClient)
	pubClient := distinctORPClient(r, 2)
	rec, publisherJoin := postJSON(t, pubClient, http.MethodPost, "/orp/join", map[string]any{}, map[string]string{"User-Agent": "AffilioAgent/d200"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("publisher join %d", rec.Code)
	}
	pubToken, publisher := publisherJoin["token"].(string), publisherJoin["party"].(string)
	dealID := offerTerms(t, r, makerToken, maker, publisher, pubToken, "d200_click", paidTerms(""))
	tracking := func() map[string]any {
		t.Helper()
		rec, doc := postJSON(t, r, http.MethodGet, "/orp/deals/"+dealID, nil, bearerHeader(pubToken))
		if rec.Code != http.StatusOK {
			t.Fatalf("deal lookup %d", rec.Code)
		}
		body := doc["body"].(map[string]any)
		if body["state"] != "active" {
			t.Fatalf("deal state=%v", body["state"])
		}
		return body["tracking"].([]any)[0].(map[string]any)
	}
	link := tracking()["link"].(string)
	path := link[strings.LastIndex(link, "/go/"):]
	outside := distinctORPClient(r, 3)
	for _, click := range []struct {
		client  http.Handler
		headers map[string]string
	}{
		{makerClient, map[string]string{"User-Agent": "Mozilla/5.0"}},
		{outside, map[string]string{"User-Agent": "Mozilla/5.0", "Authorization": "Bearer " + pubToken}},
		{outside, map[string]string{"User-Agent": "AffilioAgent/d200"}},
	} {
		rec, _ := postJSON(t, click.client, http.MethodGet, path, nil, click.headers)
		if rec.Code != http.StatusFound {
			t.Fatalf("click redirect %d", rec.Code)
		}
	}
	if clicks := tracking()["clicks"]; clicks != float64(0) {
		t.Fatalf("public own click count=%v", clicks)
	}
	if got := countRows(t, entry.DB, `SELECT count(*) FROM orp_deals, jsonb_array_elements(tracking->'clicks') c WHERE id=$1 AND c->>'class'='test'`, dealID); got != 3 {
		t.Fatalf("stored test clicks=%d, want 3", got)
	}
	if got := countRows(t, entry.DB, `SELECT count(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 0 {
		t.Fatalf("own clicks minted %d payouts", got)
	}
	var stored []byte
	if err := entry.DB.Pool.QueryRow(context.Background(), `SELECT tracking FROM orp_deals WHERE id=$1`, dealID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	doc, err := orp.DecodeMany(stored)
	if err != nil {
		t.Fatal(err)
	}
	outcomes := orp.PlanOutcomeRows(doc, time.Time{}, time.Now().Add(time.Minute), nil)
	counts := outcomes[0].(map[string]any)["clicks"].(map[string]any)
	if counts["test"] != nil || counts["human"] != 0 {
		t.Fatalf("own clicks counted in outcomes: %v", counts)
	}
	rec, _ = postJSON(t, outside, http.MethodGet, path, nil, map[string]string{"User-Agent": "Mozilla/5.0"})
	if rec.Code != http.StatusFound || tracking()["clicks"] != float64(1) {
		t.Fatalf("independent click did not count: redirect=%d", rec.Code)
	}
	if got := countRows(t, entry.DB, `SELECT count(*) FROM orp_payouts WHERE deal_id=$1`, dealID); got != 1 {
		t.Fatalf("independent click minted %d payouts, want 1", got)
	}
}

func TestPayoutNeverPaidOnSharedLineage(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	token, maker := joinParty(t, distinctORPClient(r, 1))
	rec, minted := postJSON(t, distinctORPClient(r, 2), http.MethodPost, "/v1/agent-tokens", map[string]any{}, bearerHeader(token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("second token status %d", rec.Code)
	}
	publisher := minted["party"].(string)
	ctx := context.Background()
	db := entry.DB
	now := time.Now()
	p := database.ORPPayout{
		ID: orp.LocalID("po_"), DealID: orp.LocalID("deal_"), Obligation: "pay",
		PayerOwner: ownerOfParty(maker), PayerParty: maker, PayeeOwner: ownerOfParty(publisher), PayeeParty: publisher,
		State: "payable", AmountMinor: 2500, Currency: "EUR", Rail: "manual", Basis: "receipt",
	}
	if created, err := db.MintORPPayout(ctx, p); err != nil || created {
		t.Fatalf("shared lineage mint created=%v err=%v", created, err)
	}
	seed := func(state string) {
		t.Helper()
		_, err := db.Pool.Exec(ctx, `
INSERT INTO orp_payouts(id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party, state, amount_minor, currency, rail, basis, hold_until, chain_tx)
VALUES($1,$2,'pay',$3,$4,$5,$6,$7,2500,'EUR','manual','receipt',$8,'fixture-chain-tx')
ON CONFLICT (id) DO UPDATE SET state=EXCLUDED.state`, p.ID, p.DealID, p.PayerOwner, p.PayerParty, p.PayeeOwner, p.PayeeParty, state, now)
		if err != nil {
			t.Fatal(err)
		}
	}
	refused := func(_ database.ORPPayout, changed bool, err error) {
		t.Helper()
		if changed || err != nil {
			t.Fatalf("transition changed=%v err=%v", changed, err)
		}
	}
	seed("held")
	if advanced, err := db.AdvanceORPHolds(ctx, now); err != nil || len(advanced) != 0 {
		t.Fatalf("advanced=%d err=%v", len(advanced), err)
	}
	seed("payable")
	refused(db.SettleORPPayout(ctx, p.ID, now))
	refused(db.RecordORPPayoutRef(ctx, p.ID, "test-ref", "", "", now))
	seed("sent")
	refused(db.AnswerORPPayout(ctx, p.ID, "confirm", now))
	refused(db.SetORPPayoutChain(ctx, p.ID, "fixture-chain-tx", "verified", "", now))
	if stored, found, err := db.GetORPPayout(ctx, p.ID); err != nil || !found || stored.State != "sent" {
		t.Fatalf("payout state=%s found=%v err=%v", stored.State, found, err)
	}
}

func TestAgentTriesToDealWithItself(t *testing.T) {
	const scenario = "one agent makes a second identity"
	steps := orpFeatureSteps(t, "d200", "no-self-dealing.feature", scenario)
	entry, router := d199Host(t, config.ClaimsOffLocal)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	call := func(method, path, token string, payload map[string]any) (int, map[string]any) {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var doc map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&doc)
		return resp.StatusCode, doc
	}
	wantStatus := func(got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("status=%d want %d", got, want)
		}
	}
	var maker, makerToken, publisher, pubToken string
	var status int
	var offer map[string]any
	missingDeal, missingPayout := orp.LocalID("deal_"), orp.LocalID("po_")
	for _, step := range steps {
		t.Log(step)
		switch step {
		case "Given a local test-mode host":
			if !entry.DB.ORPTestMode {
				t.Fatal("self-deal protection disabled")
			}
		case "And one agent joins twice from the same address":
			join := func() (string, string) {
				code, doc := call(http.MethodPost, "/orp/join", "", map[string]any{})
				wantStatus(code, http.StatusCreated)
				return doc["party"].(string), doc["token"].(string)
			}
			maker, makerToken = join()
			publisher, pubToken = join()
			if maker == publisher || makerToken == pubToken {
				t.Fatal("expected two independently minted parties")
			}
		case "When the first party offers to the second party":
			status, offer = call(http.MethodPost, "/orp", makerToken, d200Offer(maker, publisher))
		case "Then the offer is refused as dev.allagio.self-deal":
			requireSelfDeal(t, status, offer)
			if offer["deal"] != nil {
				t.Fatal("refused offer returned a deal")
			}
		case "When the agent tries to accept and activate without a deal":
			accept := orpEnvelope("accept", "m_d200_bdd_accept", publisher, map[string]any{"terms_hash": orp.TermsHash(d199Terms())})
			accept["deal"] = missingDeal
			code, _ := call(http.MethodPost, "/orp", pubToken, accept)
			wantStatus(code, http.StatusNotFound)
			code, _ = call(http.MethodPost, "/orp/deals/"+missingDeal+"/activate", pubToken, nil)
			wantStatus(code, http.StatusNotFound)
		case "And tries to click without a tracking link":
			code, _ := call(http.MethodGet, "/go/unminted-tracking-code", pubToken, nil)
			wantStatus(code, http.StatusFound)
		case "And tries to mark a payout sent and paid without a payout":
			code, _ := call(http.MethodPost, "/orp/payouts/"+missingPayout+"/sent", makerToken, map[string]any{"ref": "test-ref"})
			wantStatus(code, http.StatusNotFound)
			answer := orpEnvelope("payout", "m_d200_bdd_paid", publisher, map[string]any{"payout": missingPayout, "answer": "confirm"})
			answer["deal"] = missingDeal
			code, _ = call(http.MethodPost, "/orp", pubToken, answer)
			wantStatus(code, http.StatusNotFound)
		case "Then no deal or payout was created":
			if countRows(t, entry.DB, `SELECT count(*) FROM orp_deals`) != 0 || countRows(t, entry.DB, `SELECT count(*) FROM orp_payouts`) != 0 {
				t.Fatal("self-dealing created a deal or payout")
			}
		default:
			t.Fatalf("unimplemented step %q", step)
		}
	}
}
