package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func TestORPBoardBackfillsStandingOfferExpiry(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "", "073_funnel_stage_counts.sql")
	defer cleanup()
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	host := &ORPHost{Entry: entry}
	r := mountORP(entry, host)
	_, party := joinParty(t, r)
	ctx := context.Background()
	now := host.now()
	expiry := now.Add(-time.Hour).Truncate(time.Second)
	terms := testTerms()
	raw, _ := json.Marshal(terms)
	hash := orp.TermsHash(terms)
	offerID := "ofr_legacy_expired"
	if _, err := db.Pool.Exec(ctx, `
INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, created_at, listed)
VALUES($1,$2,$3,$4,$5,$6,true)`, offerID, ownerOfParty(party), party, raw, hash, now); err != nil {
		t.Fatal(err)
	}
	reply, _ := json.Marshal(orp.ListedOffer("127.0.0.1:8080", party, "m_legacy_offer", map[string]any{
		"id": offerID, "terms": terms, "terms_hash": hash, "expires": orp.Stamp(expiry),
	}, now))
	if _, err := db.CommitORP(ctx, database.ORPRecord{
		Party: party, ID: "m_legacy_offer", Hash: hash, Status: http.StatusOK, Reply: reply,
	}, database.ORPEffect{}); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../migrations/074_orp_offer_board.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	var stored time.Time
	if err := db.Pool.QueryRow(ctx, `SELECT expires_at FROM orp_offers WHERE id=$1`, offerID).Scan(&stored); err != nil || !stored.Equal(expiry) {
		t.Fatalf("expiry = %v, want %v (err %v)", stored, expiry, err)
	}
	rec, body := postJSON(t, r, http.MethodGet, "/orp/offer-board", nil, nil)
	if rec.Code != http.StatusOK || len(body["items"].([]any)) != 0 {
		t.Fatalf("expired offer on board: %d %s", rec.Code, rec.Body)
	}
}
