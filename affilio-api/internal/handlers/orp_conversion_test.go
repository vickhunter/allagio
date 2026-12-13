package handlers

import (
	"context"
	"net/http"
	"testing"

	"affilio-api/internal/services"
)

func TestSimulatedORPConversions(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, PendingDiscoverySet: true, PendingDiscovery: true}
	r := mountORP(entry, &ORPHost{Entry: entry})
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	strangerToken, _ := joinParty(t, r)
	makerID, makerKey := createTestMaker(t, db)
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET maker_id=$1 WHERE id=$2", makerID, ownerOfParty(maker)); err != nil {
		t.Fatal(err)
	}
	otherKey := "other-synthetic-maker-key"
	if _, err := db.CreateMaker(context.Background(), services.HashAPIKey(otherKey), services.KeyPrefix(otherKey), "other-maker@example.test", "Other Test Maker"); err != nil {
		t.Fatal(err)
	}
	setPlacementPublish(t, db, ownerOfParty(maker), "auto")
	setPlacementPublish(t, db, ownerOfParty(publisher), "auto")
	(&HostedHandler{DB: db, BaseURL: entry.BaseURL}).Mount(r)
	cookie, _ := sessionForOwner(t, db, ownerOfParty(publisher), entry.BaseURL)
	t.Run("place", func(t *testing.T) {
		rec, listed := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d214_offer_place", maker, map[string]any{"terms": testTerms()}), bearerHeader(makerToken))
		if rec.Code != http.StatusOK || listed["type"] != "offer" {
			t.Fatalf("place offer: %d %s", rec.Code, rec.Body)
		}
		offer := listed["body"].(map[string]any)
		rec, accepted := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("accept", "m_d214_accept_place", publisher, map[string]any{"offer": offer["id"], "terms_hash": offer["terms_hash"]}), bearerHeader(pubToken))
		if rec.Code != http.StatusOK || accepted["type"] != "deal" {
			t.Fatalf("place accept: %d %s", rec.Code, rec.Body)
		}
		assertOwnerPayout(t, r, cookie, accepted["deal"].(string), "none")
	})
	for _, tc := range []struct {
		name  string
		money map[string]any
		want  float64
	}{
		{"rate", map[string]any{"rate_bps": 2000}, 1200},
		{"fixed", map[string]any{"amount": map[string]any{"amount_minor": 450, "currency": "EUR"}}, 450},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terms := paidTerms("")
			ops := terms["obligations"].([]any)
			pay := map[string]any{"id": "commission", "action": "pay", "by": "offerer", "per": "conversion"}
			for k, v := range tc.money {
				pay[k] = v
			}
			ops[1] = pay
			rec, listed := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d204_offer_"+tc.name, maker, map[string]any{"terms": terms}), bearerHeader(makerToken))
			if rec.Code != http.StatusOK || listed["type"] != "offer" {
				t.Fatalf("offer: %d %s", rec.Code, rec.Body)
			}
			offer := listed["body"].(map[string]any)
			rec, accepted := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("accept", "m_d204_accept_"+tc.name, publisher, map[string]any{"offer": offer["id"], "terms_hash": offer["terms_hash"]}), bearerHeader(pubToken))
			if rec.Code != http.StatusOK || accepted["type"] != "deal" {
				t.Fatalf("accept: %d %s", rec.Code, rec.Body)
			}
			id := accepted["deal"].(string)
			rec, active := postJSON(t, r, http.MethodPost, "/orp/deals/"+id+"/activate", nil, bearerHeader(pubToken))
			if rec.Code != http.StatusOK || active["body"].(map[string]any)["state"] != "active" {
				t.Fatalf("activate: %d %s", rec.Code, rec.Body)
			}
			clickForDeal(t, r, id, pubToken)
			assertOwnerPayout(t, r, cookie, id, "none")
			path := "/v1/deals/" + id + "/conversions/simulate"
			basis := map[string]any{"client_id": "example-order-1", "amount_minor": 6000, "currency": "EUR"}
			before := countRows(t, db, "SELECT count(*) FROM orp_payouts")
			for _, headers := range []map[string]string{bearerHeader(pubToken), {"X-API-Key": otherKey}, bearerHeader(makerToken)} {
				rec, _ := postJSON(t, r, http.MethodPost, path, basis, headers)
				if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
					t.Fatalf("unauthorized simulate: %d %s", rec.Code, rec.Body)
				}
			}
			rec, refused := postJSON(t, r, http.MethodPost, path, basis, map[string]string{"X-Maker-Key": otherKey})
			if rec.Code != http.StatusForbidden || refused["offerer_party"] != maker {
				t.Fatalf("wrong maker: %d %s", rec.Code, rec.Body)
			}
			key := map[string]string{"X-Maker-Key": makerKey}
			entry.PendingDiscovery = false
			rec, _ = postJSON(t, r, http.MethodPost, path+"?test=1", basis, key)
			entry.PendingDiscovery = true
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
				t.Fatalf("simulate outside test mode: %d %s", rec.Code, rec.Body)
			}
			if got := countRows(t, db, "SELECT count(*) FROM orp_payouts"); got != before {
				t.Fatal("denied calls minted payouts")
			}
			rec, result := postJSON(t, r, http.MethodPost, path, basis, key)
			if rec.Code != http.StatusCreated || result["test"] != true || result["obligation"] != "commission" || result["amount_minor"] != tc.want || result["currency"] != "EUR" || result["payout_id"] == "" {
				t.Fatalf("simulate: %d %s", rec.Code, rec.Body)
			}
			rec, replay := postJSON(t, r, http.MethodPost, path, basis, map[string]string{"X-API-Key": makerKey})
			if rec.Code != http.StatusOK || replay["payout_id"] != result["payout_id"] || countRows(t, db, "SELECT count(*) FROM orp_payouts") != before+1 {
				t.Fatalf("replay: %d %s", rec.Code, rec.Body)
			}
			for _, token := range []string{makerToken, pubToken} {
				record := lastPayoutRecord(t, inboxMessages(t, r, token))
				if record["payout"] != result["payout_id"] || record["rail"] != "test" || record["state"] != "held" {
					t.Fatalf("not a test payout: %v", record)
				}
				rec, outcomes := postJSON(t, r, http.MethodGet, "/orp/deals/"+id+"/outcomes", nil, bearerHeader(token))
				if rec.Code != http.StatusOK {
					t.Fatalf("party outcomes: %d %s", rec.Code, rec.Body)
				}
				clicks := outcomes["clicks"].(map[string]any)
				totals := outcomes["totals"].([]any)
				money := totals[0].(map[string]any)
				if outcomes["conversions"] != float64(1) || clicks["human"] != float64(1) || len(totals) != 1 || money["earned_minor"] != tc.want || money["paid_test_minor"] != tc.want {
					t.Fatalf("outcomes: %s", rec.Body)
				}
			}
			rec, _ = postJSON(t, r, http.MethodGet, "/orp/deals/"+id+"/outcomes", nil, bearerHeader(strangerToken))
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
				t.Fatalf("stranger outcomes: %d %s", rec.Code, rec.Body)
			}
			p, found, err := db.GetORPPayout(context.Background(), result["payout_id"].(string))
			if err != nil || !found || p.Rail != "test" || p.SentAt != nil || p.HoldUntil != nil {
				t.Fatalf("stored payout %+v, %v", p, err)
			}
			if p.Mode != "test" || p.State != "held" {
				t.Errorf("stored simulated payout mode=%q state=%q", p.Mode, p.State)
			}
			assertOwnerPayout(t, r, cookie, id, "pending")
		})
	}
}
