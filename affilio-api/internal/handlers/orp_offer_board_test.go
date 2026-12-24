package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func TestORPBoardBackfillsStandingOfferExpiry(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "", "074_product_buyer_fields.sql")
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
	for _, name := range []string{"075_orp_offer_board.sql", "078_deal_permissions.sql"} {
		migration, err := os.ReadFile("../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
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

func TestORPBoardFillsPageWithEligibleOffers(t *testing.T) {
	entry, r := trustHost(t)
	_, party := joinParty(t, r)
	valid := testTerms()
	ended := testTerms()
	ended["ends"] = "2020-01-01T00:00:00Z"
	v04 := testTerms()
	v04["expires_at"] = "2099-01-01T00:00:00Z"
	for _, group := range []struct {
		prefix string
		terms  map[string]any
		count  int
	}{
		{"ofr_a_v04_", v04, 25},
		{"ofr_b_ended_", ended, 25},
		{"ofr_c_valid_", valid, 51},
	} {
		raw, _ := json.Marshal(group.terms)
		if _, err := entry.DB.Pool.Exec(context.Background(), `
INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, created_at, listed)
SELECT $1 || lpad(n::text, 2, '0'), $2, $3, $4, $5, '2020-01-01T00:00:00Z', true
FROM generate_series(1, $6::int) AS n`, group.prefix, ownerOfParty(party), party, raw, orp.TermsHash(group.terms), group.count); err != nil {
			t.Fatal(err)
		}
	}
	rec, body := postJSON(t, r, http.MethodGet, "/orp/offer-board", nil, nil)
	items, _ := body["items"].([]any)
	if rec.Code != http.StatusOK || len(items) != 50 {
		t.Fatalf("board got %d offers (HTTP %d), want 50: %s", len(items), rec.Code, rec.Body)
	}
	for i, item := range items {
		if id := item.(map[string]any)["offer_id"]; id != fmt.Sprintf("ofr_c_valid_%02d", i+1) {
			t.Fatalf("offer %d = %v", i, id)
		}
	}
}
