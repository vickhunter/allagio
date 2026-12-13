package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"github.com/gin-gonic/gin"
)

func TestApplyMarketQueryFillsTheForm(t *testing.T) {
	in := `<input id="offer-q" name="q" type="search" value=""><select id="offer-category" name="category"><option value="">All categories</option><option value="dev-tools">Developer tools</option></select>`
	out := applyMarketQuery(in, `host<script>`, "dev-tools")
	if !strings.Contains(out, `value="host&lt;script&gt;"`) {
		t.Fatalf("query was not escaped: %s", out)
	}
	if !strings.Contains(out, `<option value="dev-tools" selected>`) {
		t.Fatalf("category was not selected: %s", out)
	}
}

func TestMarketOfferHTMLHidesBlankFields(t *testing.T) {
	blank := database.MarketplaceOffer{OfferID: "11111111-1111-1111-1111-111111111111", ProductName: "Northwind Desk"}
	body := marketOfferHTML(blank)
	if !strings.Contains(body, "Northwind Desk") || !strings.Contains(body, "join_offer") || !strings.Contains(body, "How an agent takes this") {
		t.Fatalf("offer page missing the name or the agent call: %s", body)
	}
	if strings.Contains(body, "Cookie window") || strings.Contains(body, "Maker.") || strings.Contains(body, "<h2>Terms</h2>") || strings.Contains(body, "<h2>Quote</h2>") {
		t.Fatalf("blank fields were shown: %s", body)
	}
	full := marketOfferHTML(database.MarketplaceOffer{
		OfferID:            "22222222-2222-2222-2222-222222222222",
		ProductName:        "Northwind Desk",
		ProductTagline:     "A quiet desk",
		MakerName:          "Lumen Works",
		Category:           "dev-tools",
		CommissionType:     "percentage",
		CommissionValue:    20,
		CookieDurationDays: 30,
		Terms:              "Paid when the invoice clears",
		CommissionText:     "20% of the first payment.",
	})
	for _, phrase := range []string{"Maker. Lumen Works", "Developer tools", "Commission. 20%", "Cookie window. 30 days", "Paid when the invoice clears", "Quote", "20% of the first payment."} {
		if !strings.Contains(full, phrase) {
			t.Fatalf("missing %q in %s", phrase, full)
		}
	}
}

func TestMarketEmptyCopyNamesTheFilter(t *testing.T) {
	if got := marketEmptyCopy("hosting", "", ""); got != "No offers match this search." {
		t.Fatal(got)
	}
	if got := marketEmptyCopy("", "dev-tools", ""); got != "No offers in this category." {
		t.Fatal(got)
	}
	if got := marketEmptyCopy("", "", "verified"); got != "No verified offers." {
		t.Fatal(got)
	}
	if got := marketEmptyCopy("", "", "joined"); got != "No joined offers." {
		t.Fatal(got)
	}
}

func TestPublicOfferSearchMatchesMakerAndTerms(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	makerID, _ := createTestMaker(t, db)
	if _, err := db.Pool.Exec(ctx, `UPDATE makers SET name = 'Lumen Works' WHERE id = $1`, makerID); err != nil {
		t.Fatal(err)
	}
	var productID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,tagline,website_url,product_type,primary_category)
VALUES($1,'Northwind Desk','A quiet desk','https://northwind.test','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	var offerID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO offers(product_id,status,commission_type,commission_value,commission_currency,cookie_duration_days,landing_url,listing_trust,last_checked,source_url,commission_text,terms,category)
VALUES($1,'listed','percentage',20,'USD',30,'https://northwind.test','unverified','2026-12-11','https://northwind.test/program','20% of the first payment.','Paid when the invoice clears','dev-tools') RETURNING id`, productID).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	page := &HostedHandler{DB: db, AssetsPath: "../../../affilio-wp/admin/build"}
	landing := gin.New()
	landing.GET("/marketplace", page.Marketplace)
	landing.GET("/marketplace/:id", page.MarketplaceOffer)
	for _, path := range []string{"/marketplace?trust=unverified", "/marketplace/" + offerID} {
		rec := httptest.NewRecorder()
		landing.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Northwind Desk") || !strings.Contains(rec.Body.String(), "20% of the first payment.") {
			t.Errorf("%s did not render the offer and quote in HTML (HTTP %d)", path, rec.Code)
		}
		if strings.Contains(path, "trust=") && !strings.Contains(rec.Body.String(), `<input type="hidden" name="trust" value="unverified">`) {
			t.Errorf("%s dropped the selected trust filter", path)
		}
	}
	r := publicOfferRouter(db)
	for _, q := range []string{"lumen", "invoice", "Northwind"} {
		rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?q="+q, "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
		rows, _ := body["offers"].([]interface{})
		if len(rows) != 1 {
			t.Fatalf("%s matched %d rows", q, len(rows))
		}
		row := rows[0].(map[string]interface{})
		if row["maker_name"] != "Lumen Works" {
			t.Fatalf("maker_name %v", row["maker_name"])
		}
	}
	rec, body := doJSON(t, r, http.MethodGet, "/v1/offers/"+offerID, "", nil)
	if rec.Code != 200 {
		t.Fatalf("offer %d %s", rec.Code, rec.Body.String())
	}
	offer, _ := body["offer"].(map[string]interface{})
	if offer["product_name"] != "Northwind Desk" || offer["terms"] != "Paid when the invoice clears" {
		t.Fatalf("offer body %v", offer)
	}
	missing, _ := doJSON(t, r, http.MethodGet, "/v1/offers/11111111-1111-1111-1111-111111111111", "", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing offer %d", missing.Code)
	}
	bad, _ := doJSON(t, r, http.MethodGet, "/v1/offers/not-an-offer", "", nil)
	if bad.Code != http.StatusNotFound {
		t.Fatalf("bad id %d", bad.Code)
	}
}
