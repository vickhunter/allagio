package handlers

import (
	"context"
	"strings"
	"testing"
)

func TestOnlyCatalogOffersNeedSeedSources(t *testing.T) {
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
	var trust string
	if err := db.Pool.QueryRow(context.Background(), `
INSERT INTO offers (product_id, status, commission_type, commission_value, landing_url)
VALUES ($1, 'draft', 'percentage', 30, 'https://pasteforge.example')
RETURNING listing_trust`, productID).Scan(&trust); err != nil {
		t.Fatalf("maker draft: %v", err)
	}
	if trust != "unverified" {
		t.Fatalf("maker draft trust %s", trust)
	}
	_, err := db.Pool.Exec(context.Background(), `
INSERT INTO offers (product_id, status, commission_type, commission_value, landing_url, seed_program_id)
VALUES ($1, 'draft', 'percentage', 30, 'https://pasteforge.example', 'no-source')`, productID)
	if err == nil || !strings.Contains(err.Error(), "offers_seed_sources") {
		t.Fatalf("catalog row without sources = %v, want offers_seed_sources", err)
	}
}
