package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"affilio-api/internal/database"
)

func TestTermsOnApplicationSortsAfterQuoted(t *testing.T) {
	quotedJune := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	quotedJanuary := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	applicationDecember := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	offers := []database.MarketplaceOffer{
		{OfferID: "joined-application", ListingTrust: "joined", Category: "web3", CommissionText: "terms on application", LastChecked: &applicationDecember},
		{OfferID: "quoted-june", ListingTrust: "unverified", Category: "web3", CommissionText: "Earn 30% of the first payment.", LastChecked: &quotedJune},
		{OfferID: "quoted-january", ListingTrust: "unverified", Category: "web3", CommissionText: "Earn 20% of the first payment.", LastChecked: &quotedJanuary},
		{OfferID: "application-december", ListingTrust: "unverified", Category: "web3", CommissionText: "terms on application", LastChecked: &applicationDecember},
		{OfferID: "other-category", ListingTrust: "unverified", Category: "ai-video", CommissionText: "Earn 10% of the first payment.", LastChecked: &applicationDecember},
	}
	order := []int{0, 1, 2, 3, 4}
	scores := []int{0, 0, 0, 0, 0}
	got := sortByListingTrust(offers, order, scores)
	want := []string{"joined-application", "other-category", "quoted-june", "quoted-january", "application-december"}
	for i, id := range want {
		if offers[got[i]].OfferID != id {
			t.Fatalf("position %d = %s, want %s", i, offers[got[i]].OfferID, id)
		}
	}
	if offers[got[len(got)-1]].CommissionText != "terms on application" {
		t.Fatal("terms on application did not sort last inside its trust tier and category")
	}
}

func TestPublicOffersSortTermsOnApplicationLast(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	makerID, _ := createTestMaker(t, db)
	var productID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,website_url,product_type,primary_category)
VALUES($1,'Sort Catalog','https://sort.example','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		trust, category, text, day string
	}{
		{"joined", "web3", "terms on application", "2026-12-01"},
		{"unverified", "web3", "Earn 30% of the first payment.", "2026-06-01"},
		{"unverified", "web3", "Earn 20% of the first payment.", "2026-01-01"},
		{"unverified", "web3", "terms on application", "2026-12-11"},
		{"unverified", "ai-video", "Earn 10% of the first payment.", "2026-12-11"},
	}
	for _, row := range rows {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust,last_checked,source_url,commission_text,category)
VALUES($1,'listed','quoted',0,'https://sort.example',$2,$3,'https://sort.example/affiliates',$4,$5)`,
			productID, row.trust, row.day, row.text, row.category); err != nil {
			t.Fatal(err)
		}
	}
	r := publicOfferRouter(db)
	rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?category=web3&limit=10", "", nil)
	if rec.Code != 200 {
		t.Fatalf("web3 %d %s", rec.Code, rec.Body.String())
	}
	got := offerTexts(t, body)
	want := []string{
		"joined|terms on application|2026-12-01",
		"unverified|Earn 30% of the first payment.|2026-06-01",
		"unverified|Earn 20% of the first payment.|2026-01-01",
		"unverified|terms on application|2026-12-11",
	}
	if len(got) != len(want) {
		t.Fatalf("web3 rows %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("web3 order %v, want %v", got, want)
		}
	}
	paged := walkOfferPages(t, r, "limit=1&category=web3", "", 4)
	if len(paged) != 4 {
		t.Fatalf("paged %d", len(paged))
	}
}

func offerTexts(t *testing.T, body map[string]interface{}) []string {
	t.Helper()
	raw, _ := body["offers"].([]interface{})
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		row := item.(map[string]interface{})
		out = append(out, row["listing_trust"].(string)+"|"+row["commission_text"].(string)+"|"+row["last_checked"].(string))
	}
	return out
}
