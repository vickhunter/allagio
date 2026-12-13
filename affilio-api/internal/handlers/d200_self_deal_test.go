package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

const testORPTrustedHeader = "X-Test-Trusted-Client"

func distinctORPClient(r http.Handler, n byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ip := net.IPv4(198, 51, 100, n).String()
		req.RemoteAddr = net.JoinHostPort(ip, "1234")
		req.Header.Set(testORPTrustedHeader, ip)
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

func TestSelfDeal_SharedIPHashIsSoft(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	client := distinctORPClient(r, 1)
	token, maker := joinParty(t, client)
	pubToken, publisher := joinParty(t, client)
	if maker == publisher {
		t.Fatal("expected separate owners")
	}
	ctx := context.Background()
	if _, err := entry.DB.Pool.Exec(ctx, `UPDATE agent_join_tokens SET creator_ip_hash=''; UPDATE owners SET orp_token_lineage=NULL`); err != nil {
		t.Fatal(err)
	}
	dealID := offerTerms(t, r, token, maker, publisher, pubToken, "legacy_address", paidTerms(""))
	requireReviewLabel(t, entry.DB, dealID, "shared-address")
	clickForDeal(t, distinctORPClient(r, 2), dealID, token)
	p := lastPayoutRecord(t, inboxMessages(t, r, pubToken))
	if p["state"] != "held" {
		t.Fatalf("legacy shared-address payout: %v", p)
	}
	var released bool
	if err := entry.DB.Pool.QueryRow(ctx, `SELECT orp_release_identity_hold($1)`, p["payout"]).Scan(&released); err != nil || !released {
		t.Fatalf("operator release=%v err=%v", released, err)
	}
	if advanced, err := entry.DB.AdvanceORPHolds(ctx, time.Now().Add(time.Minute)); err != nil || len(advanced) != 1 || advanced[0].ID != p["payout"] {
		t.Fatalf("reviewed payout not advanced: count=%d err=%v", len(advanced), err)
	}

	sameOwner := d200Offer(maker, maker)
	sameOwner["id"] = "m_d200_same_owner"
	rec, doc := postJSON(t, r, http.MethodPost, "/orp", sameOwner, bearerHeader(token))
	requireSelfDeal(t, rec.Code, doc)

	// A deal opened before the guard still cannot be accepted or activated.
	dealID = orp.LocalID("deal_")
	terms := d199Terms()
	termsHash := orp.TermsHash(terms)
	_, err := entry.DB.Pool.Exec(ctx, `
INSERT INTO orp_deals(id, offerer_owner, acceptor_owner, offerer_party, acceptor_party, terms, terms_hash, state, obligations, created_at, updated_at)
VALUES($1,$2,$3,$4,$5,$6,$7,'proposed','[]',now(),now())`,
		dealID, ownerOfParty(maker), ownerOfParty(maker), maker, maker, rawJSON(terms), termsHash)
	if err != nil {
		t.Fatal(err)
	}
	accept := orpEnvelope("accept", "m_d200_old_accept", maker, map[string]any{"terms_hash": termsHash})
	accept["deal"] = dealID
	rec, doc = postJSON(t, r, http.MethodPost, "/orp", accept, bearerHeader(token))
	requireSelfDeal(t, rec.Code, doc)

	_, err = entry.DB.Pool.Exec(ctx, `UPDATE orp_deals SET state='awaiting' WHERE id=$1`, dealID)
	if err != nil {
		t.Fatal(err)
	}
	rec, doc = postJSON(t, r, http.MethodPost, "/orp/deals/"+dealID+"/activate", nil, bearerHeader(token))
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

func TestClientIP_NoPlatformNoSignal(t *testing.T) {
	for _, key := range []string{"RAILWAY_ENVIRONMENT", "RAILWAY_PROJECT_ID", "RENDER", "TRUSTED_PLATFORM"} {
		t.Setenv(key, "")
	}
	cfg := config.Load()
	entry, r := d199Host(t, config.ClaimsOffLocal)
	entry.TrustedPlatform, entry.Render, entry.Railway = cfg.TrustedPlatform, cfg.Render, cfg.Railway
	const peer = "192.0.2.10"
	rec, doc := serveOpenSignup(t, r, http.MethodPost, "/orp/join", `{}`, peer+":1234", "198.51.100.1", map[string]string{"X-Real-IP": "198.51.100.2"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	var noIdentityIP, socketHashStored bool
	err := entry.DB.Pool.QueryRow(context.Background(), `
SELECT o.orp_signup_ip_hash IS NULL, t.creator_ip_hash=$2
FROM owners o JOIN agent_join_tokens t ON t.owner_id=o.id WHERE o.id=$1`, ownerOfParty(doc["party"].(string)), entry.clientAddressHash(peer)).Scan(&noIdentityIP, &socketHashStored)
	if err != nil || !noIdentityIP || !socketHashStored {
		t.Fatalf("IP identity absent=%v socket rate-limit hash stored=%v err=%v", noIdentityIP, socketHashStored, err)
	}
}

func TestClientIP_SpoofedLeftmostXFFIgnored(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT", "")
	t.Setenv("RAILWAY_PROJECT_ID", "test-present")
	t.Setenv("RENDER", "")
	t.Setenv("TRUSTED_PLATFORM", "")
	cfg := config.Load()
	if !cfg.Railway {
		t.Fatal("Railway was not detected from the project variable")
	}
	entry, r := d199Host(t, config.ClaimsOffLocal)
	entry.Railway, entry.TrustedPlatform = cfg.Railway, cfg.TrustedPlatform
	entry.TrustedProxies = "192.0.2.0/24"
	const edgePeer, clientIP = "192.0.2.1:1234", "203.0.113.1"
	for _, tt := range []struct {
		name, peer, realIP, forwarded, wantRateIP string
		wantIdentity                              bool
	}{
		{"preferred-edge-header", edgePeer, clientIP, "198.51.100.1, 203.0.113.2", clientIP, true},
		{"edge-replaces-client-headers", edgePeer, clientIP, "198.51.100.2, 203.0.113.2", clientIP, true},
		{"xff-fallback", edgePeer, "", "198.51.100.1, " + clientIP, clientIP, true},
		{"xff-fallback-other-spoof", edgePeer, "", "198.51.100.2, " + clientIP, clientIP, true},
		{"untrusted-peer", "198.51.100.3:1234", clientIP, clientIP, "198.51.100.3", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			edge := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req.Header.Del("X-Real-IP")
				if tt.realIP != "" {
					req.Header.Set("X-Real-IP", tt.realIP)
				}
				req.Header.Set("X-Forwarded-For", tt.forwarded)
				r.ServeHTTP(w, req)
			})
			rec, doc := serveOpenSignup(t, edge, http.MethodPost, "/orp/join", `{}`, tt.peer, "198.51.100.4", map[string]string{"X-Real-IP": "198.51.100.4"})
			if rec.Code != http.StatusCreated {
				t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
			}
			var rateHash string
			var identityHash *string
			err := entry.DB.Pool.QueryRow(context.Background(), `
SELECT t.creator_ip_hash, o.orp_signup_ip_hash
FROM owners o JOIN agent_join_tokens t ON t.owner_id=o.id WHERE o.id=$1`, ownerOfParty(doc["party"].(string))).Scan(&rateHash, &identityHash)
			if err != nil || rateHash != entry.clientAddressHash(tt.wantRateIP) {
				t.Fatalf("unexpected rate-limit hash: %v", err)
			}
			if tt.wantIdentity && (identityHash == nil || *identityHash != rateHash) || !tt.wantIdentity && identityHash != nil {
				t.Fatal("stored identity does not match the trusted IP selection")
			}
		})
	}
}

func TestSelfDeal_SharedAgentHashIsSoft(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	join := func(n byte) (string, string) {
		t.Helper()
		rec, doc := postJSON(t, distinctORPClient(r, n), http.MethodPost, "/orp/join", map[string]any{}, map[string]string{"User-Agent": "AffilioAgent/d200"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
		}
		return doc["token"].(string), doc["party"].(string)
	}
	makerToken, maker := join(1)
	pubToken, publisher := join(2)
	dealID := offerTerms(t, r, makerToken, maker, publisher, pubToken, "shared_agent", paidTerms(""))
	requireReviewLabel(t, entry.DB, dealID, "shared-agent")
	clickForDeal(t, distinctORPClient(r, 3), dealID, makerToken)
	if p := lastPayoutRecord(t, inboxMessages(t, r, pubToken)); p["state"] != "held" {
		t.Fatalf("shared-agent payout: %v", p)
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
	if _, created, err := db.MintORPPayout(ctx, p); err != nil || created {
		t.Fatalf("shared lineage mint created=%v err=%v", created, err)
	}
	seed := func(state string) {
		t.Helper()
		_, err := db.Pool.Exec(ctx, `
INSERT INTO orp_payouts(id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party, state, amount_minor, currency, rail, basis, hold_until, chain_tx, mode)
VALUES($1,$2,'pay',$3,$4,$5,$6,$7,2500,'EUR','manual','receipt',$8,'fixture-chain-tx','test')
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

func TestSelfDeal_NeverPaidWithProdDefaults(t *testing.T) {
	cfg := selfDealProdDefaults(t)
	entry, router := d199HostGate(t, cfg.ClaimsCheck, true, cfg.PendingDiscovery)
	if entry.PendingDiscovery {
		t.Fatal("pending discovery enabled on host")
	}
	runSelfDealScenario(t, entry, router, testORPTrustedHeader)
}

func TestSelfDeal_RailwayProdDefaultsNeverPaid(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT", "test-present")
	t.Setenv("RAILWAY_PROJECT_ID", "")
	t.Setenv("RENDER", "")
	t.Setenv("TRUSTED_PLATFORM", "")
	t.Setenv("TRUSTED_PROXIES", "")
	cfg := selfDealProdDefaults(t)
	if !cfg.Railway || cfg.Render || cfg.TrustedPlatform != "" {
		t.Fatal("expected auto-detected Railway without a dedicated IP header")
	}
	entry, router := d199HostGate(t, cfg.ClaimsCheck, true, cfg.PendingDiscovery)
	entry.Railway, entry.TrustedPlatform, entry.TrustedProxies = cfg.Railway, cfg.TrustedPlatform, cfg.TrustedProxies
	if entry.PendingDiscovery {
		t.Fatal("pending discovery enabled on Railway host")
	}
	runSelfDealScenario(t, entry, router, "X-Real-IP")
}

func selfDealProdDefaults(t *testing.T) config.Config {
	t.Helper()
	for _, key := range []string{"CLAIMS_CHECK", "ALLAGIO_TEST_DISCOVERY"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Load()
	if cfg.PendingDiscovery {
		t.Fatal("pending discovery enabled by production defaults")
	}
	return cfg
}

func TestAgentTriesToDealWithItself(t *testing.T) {
	entry, router := d199Host(t, config.ClaimsOffLocal)
	runSelfDealScenario(t, entry, router, testORPTrustedHeader)
}

func requireReviewLabel(t *testing.T, db *database.DB, dealID, want string) {
	t.Helper()
	var label *string
	err := db.Pool.QueryRow(context.Background(), `SELECT identity_review FROM orp_deals WHERE id=$1`, dealID).Scan(&label)
	if err != nil || label == nil || *label != want {
		t.Fatalf("deal missing review label %q: %v", want, err)
	}
}

func runSelfDealScenario(t *testing.T, entry *AgentEntry, router http.Handler, edgeHeader string) {
	t.Helper()
	const scenario = "one agent makes a second identity"
	steps := orpFeatureSteps(t, "d200", "no-self-dealing.feature", scenario)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	address := byte(1)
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
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set(edgeHeader, net.IPv4(198, 51, 100, address).String())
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
	var dealID, trackPath, payoutID string
	join := func(from string) (string, string) {
		code, doc := call(http.MethodPost, "/orp/join", from, map[string]any{})
		wantStatus(code, http.StatusCreated)
		return doc["party"].(string), doc["token"].(string)
	}
	ctx := context.Background()
	missingDeal, missingPayout := orp.LocalID("deal_"), orp.LocalID("po_")
	for _, step := range steps {
		t.Log(step)
		switch step {
		case "Given a local test-mode host":
			// Both runners use a local HTTP host and test payments.
		case "And one agent joins twice from the same address":
			maker, makerToken = join("")
			code, minted := call(http.MethodPost, "/v1/agent-tokens", makerToken, map[string]any{})
			wantStatus(code, http.StatusCreated)
			pubToken = minted["access_token"].(string)
			code, second := call(http.MethodPost, "/orp/join", pubToken, map[string]any{})
			wantStatus(code, http.StatusOK)
			publisher = second["party"].(string)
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
		case "Given a second owner with independent lineage joins from the same address":
			publisher, pubToken = join("")
			var independent bool
			err := entry.DB.Pool.QueryRow(ctx, `
SELECT a.id<>b.id AND a.orp_token_lineage<>b.orp_token_lineage
       AND a.orp_signup_ip_hash=b.orp_signup_ip_hash AND a.orp_agent_hash IS NULL AND b.orp_agent_hash IS NULL
FROM owners a, owners b WHERE a.id=$1 AND b.id=$2`, ownerOfParty(maker), ownerOfParty(publisher)).Scan(&independent)
			if err != nil || !independent {
				t.Fatalf("want separate owners and lineages with only a shared address: %v", err)
			}
			if err := entry.DB.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "auto"}); err != nil {
				t.Fatal(err)
			}
		case "When the parties offer, accept and activate a shared-address deal":
			msg := d200Offer(maker, publisher)
			msg["id"] = "m_d200_soft_offer"
			code, doc := call(http.MethodPost, "/orp", makerToken, msg)
			wantStatus(code, http.StatusOK)
			dealID = doc["deal"].(string)
			accept := orpEnvelope("accept", "m_d200_soft_accept", publisher, map[string]any{"terms_hash": doc["body"].(map[string]any)["terms_hash"]})
			accept["deal"] = dealID
			code, _ = call(http.MethodPost, "/orp", pubToken, accept)
			wantStatus(code, http.StatusOK)
			code, doc = call(http.MethodPost, "/orp/deals/"+dealID+"/activate", pubToken, nil)
			wantStatus(code, http.StatusOK)
			body := doc["body"].(map[string]any)
			if body["state"] != "active" {
				t.Fatalf("deal state=%v", body["state"])
			}
			link := body["tracking"].([]any)[0].(map[string]any)["link"].(string)
			trackPath = link[strings.LastIndex(link, "/go/"):]
			requireReviewLabel(t, entry.DB, dealID, "shared-address")
		case "And the agent clicks its own tracked link":
			code, _ := call(http.MethodGet, trackPath, "", nil)
			wantStatus(code, http.StatusFound)
		case "Then the own click is test and no human click or payout is counted":
			if got := countRows(t, entry.DB, `SELECT count(*) FROM orp_deals, jsonb_array_elements(tracking->'clicks') c WHERE id=$1 AND c->>'class'='test' AND (c->>'own')::boolean`, dealID); got != 1 {
				t.Fatalf("own test clicks=%d", got)
			}
			code, doc := call(http.MethodGet, "/orp/deals/"+dealID, pubToken, nil)
			wantStatus(code, http.StatusOK)
			if clicks := doc["body"].(map[string]any)["tracking"].([]any)[0].(map[string]any)["clicks"]; clicks != float64(0) {
				t.Fatalf("human click count=%v", clicks)
			}
			if countRows(t, entry.DB, `SELECT count(*) FROM orp_payouts WHERE deal_id=$1`, dealID) != 0 {
				t.Fatal("own click minted a payout")
			}
		case "When an independent visitor supplies a qualifying click":
			address = 2
			code, _ := call(http.MethodGet, trackPath, "", nil)
			wantStatus(code, http.StatusFound)
			var state string
			if err := entry.DB.Pool.QueryRow(ctx, `SELECT id, state FROM orp_payouts WHERE deal_id=$1`, dealID).Scan(&payoutID, &state); err != nil || state != "held" {
				t.Fatalf("payout state=%s err=%v", state, err)
			}
		case "And the parties try to mark the held payout sent and paid":
			if advanced, err := entry.DB.AdvanceORPHolds(ctx, time.Now().Add(time.Hour)); err != nil || len(advanced) != 0 {
				t.Fatalf("advanced=%d err=%v", len(advanced), err)
			}
			code, _ := call(http.MethodPost, "/orp/payouts/"+payoutID+"/sent", makerToken, map[string]any{"ref": "test-ref"})
			wantStatus(code, http.StatusConflict)
			answer := orpEnvelope("payout", "m_d200_soft_paid", publisher, map[string]any{"payout": payoutID, "answer": "confirm"})
			answer["deal"] = dealID
			code, _ = call(http.MethodPost, "/orp", pubToken, answer)
			wantStatus(code, http.StatusConflict)
		case "Then the payout is still held for review and does not count as earnings":
			p, found, err := entry.DB.GetORPPayout(ctx, payoutID)
			if err != nil || !found || p.State != "held" {
				t.Fatalf("payout state=%s found=%v err=%v", p.State, found, err)
			}
			earned, err := entry.DB.ORPOutcomeEarned(ctx, dealID, time.Time{}, time.Now().Add(time.Hour))
			if err != nil || len(earned) != 0 {
				t.Fatalf("held payout in earnings: rows=%d err=%v", len(earned), err)
			}
		default:
			t.Fatalf("unimplemented step %q", step)
		}
	}
}
