package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"affilio-api/internal/database"
)

func TestD210_SpoofFromUntrustedPeerHeld(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT", "test-present")
	t.Setenv("TRUSTED_PROXIES", "")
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
		case "Given a local Railway-mode host with no trusted proxy configured":
			if !entry.Railway || entry.TrustedProxies != "" || entry.TrustedPlatform != "" {
				t.Fatal("unexpected proxy configuration")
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
	headers := map[string]string{}
	if realIP != "" {
		headers["X-Real-IP"] = realIP
	}
	rec, doc := serveOpenSignup(t, router, http.MethodPost, "/orp/join", `{}`, peer, forwarded, headers)
	if rec.Code != http.StatusCreated {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	return doc["token"].(string), doc["party"].(string)
}

func requireD210JoinIP(t *testing.T, entry *AgentEntry, party, wantIP string) {
	t.Helper()
	if n := countRows(t, entry.DB, `
SELECT count(*) FROM owners o JOIN agent_join_tokens t ON t.owner_id=o.id
WHERE o.id=$1 AND o.orp_signup_ip_hash=$2 AND t.creator_ip_hash=$2`, ownerOfParty(party), entry.clientAddressHash(wantIP)); n != 1 {
		t.Fatal("identity and rate limit did not use the expected address")
	}
}
