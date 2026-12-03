package handlers

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestPasteScriptMakerOffersAreVerified guards the local paste fixture.
// offers.listing_trust defaults to unverified, and offers_seed_sources
// rejects an unverified row that has no last_checked and source_url.
// A maker draft is verified, the same value CreateOffer writes.
func TestPasteScriptMakerOffersAreVerified(t *testing.T) {
	raw, err := os.ReadFile("../../../cli/scripts/paste-test.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	inserts := 0
	for _, line := range strings.Split(script, "\n") {
		if !strings.Contains(line, "INSERT INTO offers") {
			continue
		}
		inserts++
		if !strings.Contains(line, "listing_trust") {
			t.Fatalf("maker offer insert omits listing_trust, so it stores unverified and violates offers_seed_sources: %s", strings.TrimSpace(line))
		}
	}
	if inserts < 2 {
		t.Fatalf("paste-test.sh offer inserts = %d, want the trusted and review fixtures", inserts)
	}
	if strings.Count(script, "'verified'") < inserts {
		t.Fatal("each paste-test.sh offer insert must store listing_trust verified")
	}
}

func TestMakerOfferInsertWithoutTrustViolatesSeedSources(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	var productID string
	if err := db.Pool.QueryRow(context.Background(), `
INSERT INTO makers (api_key_hash, api_key_prefix, email, name)
VALUES ('hash', 'prefix', 'paste-constraint@example.com', 'Paste Forge')
RETURNING id`).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(context.Background(), `
INSERT INTO products (maker_id, name, website_url, product_type, primary_category, readiness_status)
VALUES ($1, 'Paste Forge', 'https://pasteforge.example', 'saas', 'devtools', 'ready')
RETURNING id`, productID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	_, err := db.Pool.Exec(context.Background(), `
INSERT INTO offers (product_id, status, commission_type, commission_value, landing_url)
VALUES ($1, 'draft', 'percentage', 30, 'https://pasteforge.example')`, productID)
	if err == nil || !strings.Contains(err.Error(), "offers_seed_sources") {
		t.Fatalf("omitted listing_trust = %v, want offers_seed_sources", err)
	}
	var id string
	if err := db.Pool.QueryRow(context.Background(), `
INSERT INTO offers (product_id, status, commission_type, commission_value, landing_url, listing_trust)
VALUES ($1, 'draft', 'percentage', 30, 'https://pasteforge.example', 'verified')
RETURNING id`, productID).Scan(&id); err != nil {
		t.Fatalf("verified maker draft: %v", err)
	}
}
