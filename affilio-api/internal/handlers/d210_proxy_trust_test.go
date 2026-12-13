package handlers

import (
	"affilio-api/internal/chainpay"
	"affilio-api/internal/config"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
)

func TestD210_SpoofFromUntrustedPeerHeld(t *testing.T) {
	runD210UnlistedPeer(t, false)
}

func TestD210_ListedProxiesOnlyTrusted(t *testing.T) {
	runD210UnlistedPeer(t, true)
}

func TestD210_TrustedPlatformHeaderMissingFallsBackToSocket(t *testing.T) {
	const peer = "192.0.2.30"
	for _, tc := range []struct {
		name, platformIP string
	}{
		{name: "missing"},
		{name: "invalid", platformIP: "not-an-ip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RAILWAY_ENVIRONMENT", "test-present")
			t.Setenv("ALLAGIO_LIVE_PAYOUTS", "")
			t.Setenv("TRUSTED_PROXIES", "")
			t.Setenv("TRUSTED_PLATFORM", testORPTrustedHeader)
			t.Setenv("RENDER", "")
			cfg := selfDealProdDefaults(t)
			entry, router := d199HostGate(t, cfg.ClaimsCheck, true, cfg.PendingDiscovery)
			entry.Railway, entry.Render = cfg.Railway, cfg.Render
			entry.TrustedPlatform, entry.TrustedProxies = cfg.TrustedPlatform, cfg.TrustedProxies
			entry.DB.PayoutPolicy = cfg.PayoutPolicy()
			join := func(port, forwarded, realIP string) (string, string) {
				t.Helper()
				headers := map[string]string{"X-Real-IP": realIP}
				if tc.platformIP != "" {
					headers[cfg.TrustedPlatform] = tc.platformIP
				}
				rec, doc := serveOpenSignup(t, router, http.MethodPost, "/orp/join", `{}`, peer+":"+port, forwarded, headers)
				if rec.Code != http.StatusCreated {
					t.Fatalf("join: %d %s", rec.Code, rec.Body)
				}
				party := doc["party"].(string)
				requireD210JoinIP(t, entry, party, peer)
				return doc["token"].(string), party
			}
			makerToken, maker := join("1234", "198.51.100.1", "203.0.113.1")
			pubToken, publisher := join("5678", "198.51.100.2", "203.0.113.2")
			if err := entry.DB.SaveStepModes(context.Background(), ownerOfParty(maker), "", database.StepModes{Payout: "auto"}); err != nil {
				t.Fatal(err)
			}
			deal := offerTerms(t, router, makerToken, maker, publisher, pubToken, "d210_platform", paidTerms(""))
			clickForDeal(t, distinctORPClient(router, 3), deal, makerToken)
			requireReviewLabel(t, entry.DB, deal, "shared-address")
			if p := lastPayoutRecord(t, inboxMessages(t, router, pubToken)); p["state"] != "held" {
				t.Fatalf("payout state=%v, want held", p["state"])
			}
		})
	}
}

func runD210UnlistedPeer(t *testing.T, checkListed bool) {
	t.Helper()
	t.Setenv("RAILWAY_ENVIRONMENT", "test-present")
	t.Setenv("TRUSTED_PROXIES", "192.0.2.20")
	t.Setenv("TRUSTED_PLATFORM", "")
	t.Setenv("RENDER", "")
	cfg := selfDealProdDefaults(t)
	entry, router := d199HostGate(t, cfg.ClaimsCheck, true, cfg.PendingDiscovery)
	entry.Railway, entry.TrustedPlatform, entry.TrustedProxies = cfg.Railway, cfg.TrustedPlatform, cfg.TrustedProxies
	const peer = "192.0.2.10"
	ctx := context.Background()
	var makerToken, maker, pubToken, publisher, dealID string
	for _, step := range orpFeatureSteps(t, "d210", "proxy-trust.feature", "a direct peer cannot change its address identity") {
		t.Log(step)
		switch step {
		case "Given a local Railway-mode host with an explicit trusted proxy":
			if !entry.Railway || entry.TrustedProxies == "" || entry.TrustedPlatform != "" {
				t.Fatal("unexpected proxy configuration")
			}
			if checkListed {
				_, party := d210Join(t, router, "192.0.2.20:1234", "198.51.100.3", "203.0.113.3")
				requireD210JoinIP(t, entry, party, "198.51.100.3")
			}
		case "When one direct peer joins twice with different forwarding headers":
			makerToken, maker = d210Join(t, router, peer+":1234", "198.51.100.1", "203.0.113.1")
			pubToken, publisher = d210Join(t, router, peer+":5678", "198.51.100.2", "203.0.113.2")
		case "Then both independent parties share the socket address identity":
			if maker == publisher {
				t.Fatal("expected separate owners")
			}
			for _, party := range []string{maker, publisher} {
				requireD210JoinIP(t, entry, party, peer)
			}
		case "When both parties activate a deal and an independent visitor clicks":
			if err := entry.DB.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "auto"}); err != nil {
				t.Fatal(err)
			}
			dealID = offerTerms(t, router, makerToken, maker, publisher, pubToken, "d210", paidTerms(""))
			visitor := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req.RemoteAddr = "192.0.2.11:1234"
				router.ServeHTTP(w, req)
			})
			clickForDeal(t, visitor, dealID, makerToken)
		case "Then the deal is labelled shared-address and its payout stays held":
			requireReviewLabel(t, entry.DB, dealID, "shared-address")
			payout := lastPayoutRecord(t, inboxMessages(t, router, pubToken))
			if payout["state"] != "held" {
				t.Fatalf("expected held payout, got %v", payout["state"])
			}
			id := payout["payout"].(string)
			if advanced, err := entry.DB.AdvanceORPHolds(ctx, time.Now().Add(time.Hour)); err != nil || len(advanced) != 0 {
				t.Fatalf("unreviewed payout advanced: rows=%d err=%v", len(advanced), err)
			}
			rec, _ := postJSON(t, router, http.MethodPost, "/orp/payouts/"+id+"/sent", map[string]any{"ref": "test-ref"}, bearerHeader(makerToken))
			if rec.Code != http.StatusConflict {
				t.Fatalf("unreviewed payout sent: %d", rec.Code)
			}
			answer := orpEnvelope("payout", "m_d210_confirm", publisher, map[string]any{"payout": id, "answer": "confirm"})
			answer["deal"] = dealID
			rec, _ = postJSON(t, router, http.MethodPost, "/orp", answer, bearerHeader(pubToken))
			if rec.Code != http.StatusConflict {
				t.Fatalf("unreviewed payout confirmed: %d", rec.Code)
			}
			if p, found, err := entry.DB.GetORPPayout(ctx, id); err != nil || !found || p.State != "held" {
				t.Fatalf("payout state=%s found=%v err=%v", p.State, found, err)
			}
		default:
			t.Fatalf("unimplemented step %q", step)
		}
	}
}

func TestD210_TestModeRailwayHonorsEdgeHeader(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT", "test-present")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("TRUSTED_PLATFORM", "")
	t.Setenv("ALLAGIO_LIVE_PAYOUTS", "")
	cfg := selfDealProdDefaults(t)
	entry, router := d199HostGate(t, cfg.ClaimsCheck, true, cfg.PendingDiscovery)
	entry.Railway, entry.TrustedPlatform, entry.TrustedProxies = cfg.Railway, cfg.TrustedPlatform, cfg.TrustedProxies
	entry.DB.PayoutPolicy = cfg.PayoutPolicy()
	const peer = "192.0.2.201"
	t.Cleanup(func() {
		railwayEdgePeers.Lock()
		delete(railwayEdgePeers.seen, peer)
		railwayEdgePeers.Unlock()
	})
	var logs bytes.Buffer
	out := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(out) })

	ctx := context.Background()
	var makerToken, maker, pubToken, publisher, sameToken, same string
	join := func(realIP, forwarded string) (string, string) {
		t.Helper()
		rec, doc := d210JoinRequest(t, router, peer+":1234", realIP, forwarded)
		if strings.Contains(rec.Body.String(), peer) || strings.Contains(fmt.Sprint(rec.Header()), peer) {
			t.Fatal("socket peer leaked into join response")
		}
		return doc["token"].(string), doc["party"].(string)
	}
	for _, step := range orpFeatureSteps(t, "d210", "proxy-trust.feature", "the test-mode edge keeps client identities distinct") {
		t.Log(step)
		switch step {
		case "Given a Railway test-mode host without an allowlist":
			if !cfg.Railway || cfg.LivePayouts || cfg.TrustedProxies != "" {
				t.Fatal("unexpected proxy or payout configuration")
			}
		case "When clients join through one edge peer":
			makerToken, maker = join("198.51.100.1", "203.0.113.1")
			pubToken, publisher = join("198.51.100.2", "203.0.113.1")
			sameToken, same = join("198.51.100.1", "203.0.113.2")
			requireD210JoinIP(t, entry, maker, "198.51.100.1")
			requireD210JoinIP(t, entry, publisher, "198.51.100.2")
			requireD210JoinIP(t, entry, same, "198.51.100.1")
			if err := entry.DB.SaveStepModes(ctx, ownerOfParty(maker), "", database.StepModes{Payout: "auto"}); err != nil {
				t.Fatal(err)
			}
		case "Then distinct clients can complete a test payout but a shared address stays held":
			visitor := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req.RemoteAddr = peer + ":1234"
				req.Header.Set("X-Real-IP", "198.51.100.3")
				router.ServeHTTP(w, req)
			})
			deal := offerTerms(t, router, makerToken, maker, publisher, pubToken, "d210_test_distinct", paidTerms(""))
			clickForDeal(t, visitor, deal, makerToken)
			p := lastPayoutRecord(t, inboxMessages(t, router, pubToken))
			answer := orpEnvelope("payout", "m_d210_test_paid", publisher, map[string]any{"payout": p["payout"], "answer": "confirm"})
			answer["deal"] = deal
			rec, doc := postJSON(t, router, http.MethodPost, "/orp", answer, bearerHeader(pubToken))
			if rec.Code != http.StatusOK || doc["body"].(map[string]any)["state"] != "paid" {
				t.Fatalf("distinct test payout did not reach paid: %d %s", rec.Code, rec.Body)
			}
			deal = offerTerms(t, router, makerToken, maker, same, sameToken, "d210_test_shared", paidTerms(""))
			clickForDeal(t, visitor, deal, makerToken)
			requireReviewLabel(t, entry.DB, deal, "shared-address")
			if p := lastPayoutRecord(t, inboxMessages(t, router, sameToken)); p["state"] != "held" {
				t.Fatalf("shared payout state=%v", p["state"])
			}
		case "And the edge peer is logged only on the server":
			if n := strings.Count(logs.String(), "event=railway_edge_peer peer="+peer+" client_ip_source=x-real-ip"); n != 1 {
				t.Fatalf("edge peer log count=%d", n)
			}
			if strings.Contains(logs.String(), "198.51.100.") || strings.Contains(logs.String(), "203.0.113.") || strings.Contains(logs.String(), makerToken) {
				t.Fatal("logged a client header or token")
			}
		default:
			t.Fatalf("unimplemented step %q", step)
		}
	}
}

func TestD210_LivePayoutsFailClosedWithoutTrustedProxies(t *testing.T) {
	t.Setenv("ALLAGIO_LIVE_PAYOUTS", "1")
	t.Setenv("TRUSTED_PROXIES", "")
	cfg := config.Load()
	blocked := cfg.PayoutPolicy()
	if !errors.Is(blocked.Validate(), chainpay.ErrPayoutsNeedTrustedProxies) {
		t.Fatal("startup would accept live mode with no trusted proxies")
	}
	t.Setenv("TRUSTED_PROXIES", "192.0.2.20")
	allowed := config.Load().PayoutPolicy()
	if err := allowed.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, rail := range []string{chainpay.RailBase, chainpay.RailX402} {
		t.Run(rail, func(t *testing.T) {
			entry, router := d199Host(t, "")
			db := entry.DB
			db.PayoutPolicy = allowed
			makerToken, maker := joinParty(t, distinctORPClient(router, 1))
			pubToken, publisher := joinParty(t, distinctORPClient(router, 2))
			terms := chainTerms()
			terms["obligations"].([]any)[1].(map[string]any)["rail"] = rail
			deal := offerTerms(t, router, makerToken, maker, publisher, pubToken, "d210_live", terms)
			clickForDeal(t, distinctORPClient(router, 3), deal, makerToken)
			payout := lastPayoutRecord(t, inboxMessages(t, router, pubToken))
			id := payout["payout"].(string)
			ctx := context.Background()
			if err := db.SetORPPayoutWallet(ctx, ownerOfParty(publisher), chainpay.BaseMainnet, chainTestWallet); err != nil {
				t.Fatal(err)
			}
			ref := chainTestTx
			if rail == chainpay.RailX402 {
				ref = chainpay.BaseMainnet + ":" + ref
			}
			send := func() (*httptest.ResponseRecorder, map[string]any) {
				return postJSON(t, router, http.MethodPost, "/orp/payouts/"+id+"/sent", map[string]any{"ref": ref}, bearerHeader(makerToken))
			}
			requireState := func(want string) {
				t.Helper()
				if p, found, err := db.GetORPPayout(ctx, id); err != nil || !found || p.State != want || (want == "payable" && p.Ref != "") {
					t.Fatalf("payout state=%s found=%v err=%v, want %s", p.State, found, err, want)
				}
			}
			requireBlocked := func(rec *httptest.ResponseRecorder, doc map[string]any, code string) {
				t.Helper()
				body, _ := doc["body"].(map[string]any)
				if rec.Code != http.StatusServiceUnavailable || body["code"] != code {
					t.Fatalf("unexpected payout response: %d %s", rec.Code, rec.Body)
				}
			}
			db.PayoutPolicy = chainpay.PayoutPolicy{}
			rec, doc := send()
			requireBlocked(rec, doc, "dev.allagio.live-payouts-disabled")
			db.PayoutPolicy = blocked
			rec, doc = send()
			requireBlocked(rec, doc, "dev.allagio.payouts-need-trusted-proxies")
			if rail == chainpay.RailBase {
				now := time.Now()
				if _, changed, err := db.SettleORPPayout(ctx, id, now); err != nil || changed {
					t.Fatalf("DB settled blocked payout: changed=%v err=%v", changed, err)
				}
				if _, err := db.Pool.Exec(ctx, `UPDATE orp_payouts SET state='held', hold_until=$2 WHERE id=$1`, id, now); err != nil {
					t.Fatal(err)
				}
				if advanced, err := db.AdvanceORPHolds(ctx, now); err != nil || len(advanced) != 0 {
					t.Fatalf("hold sweep advanced blocked payout: rows=%d err=%v", len(advanced), err)
				}
				requireState("held")
				db.PayoutPolicy = allowed
				if advanced, err := db.AdvanceORPHolds(ctx, now); err != nil || len(advanced) != 1 {
					t.Fatalf("hold sweep did not advance enabled payout: rows=%d err=%v", len(advanced), err)
				}
				db.PayoutPolicy = blocked
			}
			chainTx := chainpay.BaseMainnet + ":" + chainTestTx
			if _, changed, err := db.RecordORPPayoutRef(ctx, id, ref, chainTx, chainTestWallet, time.Now()); changed || !errors.Is(err, chainpay.ErrPayoutsNeedTrustedProxies) {
				t.Fatalf("DB accepted blocked ref: changed=%v err=%v", changed, err)
			}
			requireState("payable")
			db.PayoutPolicy = allowed
			if rec, _ := send(); rec.Code != http.StatusOK {
				t.Fatalf("allowed payout response: %d %s", rec.Code, rec.Body)
			}
			requireState("sent")
			db.PayoutPolicy = blocked
			answer := orpEnvelope("payout", "m_d210_live_blocked", publisher, map[string]any{"payout": id, "answer": "confirm"})
			answer["deal"] = deal
			rec, doc = postJSON(t, router, http.MethodPost, "/orp", answer, bearerHeader(pubToken))
			requireBlocked(rec, doc, "dev.allagio.payouts-need-trusted-proxies")
			if _, changed, err := db.SetORPPayoutChain(ctx, id, chainTx, "verified", "", time.Now()); err != nil || changed {
				t.Fatalf("DB verified blocked payout: changed=%v err=%v", changed, err)
			}
			if open, err := db.ListORPChainOpen(ctx, "", 100); err != nil || len(open) != 0 {
				t.Fatalf("chain sweep included blocked payout: rows=%d err=%v", len(open), err)
			}
			requireState("sent")
		})
	}
}

func TestD210_TrustedRangePeerHeaderHonored(t *testing.T) {
	entry, router := d199Host(t, "")
	entry.Railway, entry.TrustedPlatform, entry.TrustedProxies = true, "", "100.64.0.0/24"
	const peer = "100.64.0.7:1234"
	makerToken, maker := d210Join(t, router, peer, "198.51.100.1", "203.0.113.1")
	pubToken, publisher := d210Join(t, router, peer, "", "198.51.100.1, 198.51.100.2")
	sameToken, same := d210Join(t, router, peer, "198.51.100.1", "203.0.113.2")
	requireD210JoinIP(t, entry, maker, "198.51.100.1")
	requireD210JoinIP(t, entry, publisher, "198.51.100.2")
	requireD210JoinIP(t, entry, same, "198.51.100.1")
	distinct := offerTerms(t, router, makerToken, maker, publisher, pubToken, "d210_distinct", paidTerms(""))
	if countRows(t, entry.DB, `SELECT count(*) FROM orp_deals WHERE id=$1 AND identity_review IS NULL`, distinct) != 1 {
		t.Fatal("distinct edge clients were marked as shared")
	}
	shared := offerTerms(t, router, makerToken, maker, same, sameToken, "d210_shared", paidTerms(""))
	requireReviewLabel(t, entry.DB, shared, "shared-address")
}

func TestD210_LandingUsesSharedResolver(t *testing.T) {
	entry, router := d199Host(t, "")
	entry.Railway, entry.TrustedPlatform, entry.TrustedProxies = true, "", "100.64.0.7"
	hosted := &HostedHandler{DB: entry.DB, EventLimiter: NewIPRateLimiter(1, time.Minute), Railway: entry.Railway, TrustedProxies: entry.TrustedProxies}
	router.POST("/api/events", hosted.RecordLandingEvent)
	for _, tc := range []struct {
		peer, realIP, forwarded, wantIP string
		status                          int
	}{
		{"100.64.0.7:1234", "198.51.100.1", "203.0.113.1", "198.51.100.1", http.StatusNoContent},
		{"100.64.0.7:1234", "", "203.0.113.2, 198.51.100.1", "198.51.100.1", http.StatusTooManyRequests},
		{"100.64.0.7:1234", "198.51.100.2", "", "198.51.100.2", http.StatusNoContent},
		{"127.0.0.1:1234", "198.51.100.1", "", "127.0.0.1", http.StatusNoContent},
		{"127.0.0.1:5678", "198.51.100.2", "", "127.0.0.1", http.StatusTooManyRequests},
	} {
		_, party := d210Join(t, router, tc.peer, tc.realIP, tc.forwarded)
		requireD210JoinIP(t, entry, party, tc.wantIP)
		rec := postLandingEventFrom(t, router, `{"event":"landing_view","source":"test"}`, "", nil, "", tc.peer, tc.forwarded, tc.realIP)
		if rec.Code != tc.status {
			t.Fatalf("landing event status=%d want=%d", rec.Code, tc.status)
		}
	}
}

func d210Join(t *testing.T, router http.Handler, peer, realIP, forwarded string) (string, string) {
	t.Helper()
	_, doc := d210JoinRequest(t, router, peer, realIP, forwarded)
	return doc["token"].(string), doc["party"].(string)
}

func d210JoinRequest(t *testing.T, router http.Handler, peer, realIP, forwarded string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	headers := map[string]string{}
	if realIP != "" {
		headers["X-Real-IP"] = realIP
	}
	rec, doc := serveOpenSignup(t, router, http.MethodPost, "/orp/join", `{}`, peer, forwarded, headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	return rec, doc
}

func requireD210JoinIP(t *testing.T, entry *AgentEntry, party, wantIP string) {
	t.Helper()
	if n := countRows(t, entry.DB, `
SELECT count(*) FROM owners o JOIN agent_join_tokens t ON t.owner_id=o.id
WHERE o.id=$1 AND o.orp_signup_ip_hash=$2 AND t.creator_ip_hash=$2`, ownerOfParty(party), entry.clientAddressHash(wantIP)); n != 1 {
		t.Fatal("identity and rate limit did not use the expected address")
	}
}
