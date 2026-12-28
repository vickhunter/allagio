package handlers

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"affilio-api/internal/database"
)

func TestApplyMarketQueryFillsTheForm(t *testing.T) {
	in := `<input id="offer-q" name="q" type="search" value=""><select id="offer-category" name="category"><option value="">All categories</option><option value="dev-tools">Developer tools</option></select><!--market-trust-->`
	out := applyMarketQuery(in, `host<script>`, "dev-tools", "verified")
	if !strings.Contains(out, `value="host&lt;script&gt;"`) {
		t.Fatalf("query was not escaped: %s", out)
	}
	if !strings.Contains(out, `<option value="dev-tools" selected>`) {
		t.Fatalf("category was not selected: %s", out)
	}
	if !strings.Contains(out, `<input type="hidden" name="trust" value="verified">`) {
		t.Fatalf("trust was not kept: %s", out)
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

func TestMarketListSeparatesOwnersFromCollected(t *testing.T) {
	collected := database.MarketplaceOffer{OfferID: "c", ProductName: "Collected Program", ListingTrust: "unverified", SourceURL: "https://programs.example/terms"}
	joined := database.MarketplaceOffer{OfferID: "j", ProductName: "Joined Program", ListingTrust: "joined"}
	owned := database.MarketplaceOffer{OfferID: "o", ProductName: "Owner Offer", ListingTrust: "unverified"}
	both := marketListHTML([]database.MarketplaceOffer{owned, joined, collected}, "", "", "", "", true)
	at := func(phrase string) int { return strings.Index(both, phrase) }
	if at(ownedHeading) < 0 || at("Owner Offer") < at(ownedHeading) || at(collectedHeading) < at("Owner Offer") || at("Joined Program") < at(collectedNote) || at("Collected Program") < at(collectedNote) {
		t.Fatalf("shelves are mixed: %s", both)
	}
	programs := []database.MarketplaceOffer{collected}
	if body := marketListHTML(programs, "", "", "", "", true); !strings.Contains(body, noOwned) {
		t.Fatalf("the first page does not say that no owner has an offer: %s", body)
	}
	for name, body := range map[string]string{
		"later page": marketListHTML(programs, "", "", "", "", false),
		"search":     marketListHTML(programs, "desk", "", "", "", true),
	} {
		if strings.Contains(body, noOwned) {
			t.Fatalf("%s says that no owner has an offer: %s", name, body)
		}
	}
	shell := readRepo(t, repoRoot(t), "ui/landing/src/marketplace/trust.mjs")
	for _, line := range []string{ownedHeading, ownedNote, noOwned, collectedHeading, collectedNote} {
		if !strings.Contains(shell, "'"+line+"'") {
			t.Fatalf("the page and the plain list say different things: %s", line)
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

func TestRelatedPublicOffersKeepExactFiltersAndPaging(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	maker := insertPublisherMaker(t, db)
	add := func(name, category, trust, status string) string {
		t.Helper()
		_, offer := insertPublisherOffer(t, db, maker, "none", "percentage", "USD", name, nil)
		if _, err := db.Pool.Exec(ctx, `UPDATE offers SET category=$2, listing_trust=$3, status=$4,
			last_checked=CURRENT_DATE, source_url='https://catalog.example/program' WHERE id=$1`, offer, category, trust, status); err != nil {
			t.Fatal(err)
		}
		return offer
	}
	exact := add("Email Marketing Editor", "email-newsletter", "verified", "listed")
	otherExact := add("Email Marketing Metrics", "marketing-seo", "verified", "listed")
	related := add("Traffic Desk", "analytics", "verified", "listed")
	add("Campaign Planner", "marketing-seo", "joined", "listed")
	add("Unlisted Traffic Tool", "analytics", "verified", "draft")

	r := publicOfferRouter(db)
	hosted := &HostedHandler{DB: db, AssetsPath: t.TempDir()}
	shell := `<input id="offer-q" name="q" type="search" value=""><!--market-trust--><!--market-results-->`
	if err := os.WriteFile(filepath.Join(hosted.AssetsPath, "marketplace.html"), []byte(shell), 0600); err != nil {
		t.Fatal(err)
	}
	r.GET("/related-market", hosted.Marketplace)
	api := func(query string) map[string]any {
		t.Helper()
		rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?"+query, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("offers: %d %v", rec.Code, body)
		}
		return body
	}
	check := func(body map[string]any, field string, want string) map[string]any {
		t.Helper()
		items, _ := body[field].([]any)
		if len(items) != 1 {
			t.Fatalf("expected one %s: %v", field, body)
		}
		item := items[0].(map[string]any)
		if item["offer_id"] != want {
			t.Fatalf("wrong %s: %v", field, item)
		}
		return item
	}
	const query = "q=email+marketing&trust=verified&limit=1"
	before := api(query)
	withRelated := api(query + "&related=1")
	if got := check(withRelated, "related_offers", related); got["reason"] != relatedOfferReason {
		t.Fatalf("unlabeled relationship: %v", got)
	}
	check(withRelated, "offers", exact)
	delete(withRelated, "related_offers")
	if !reflect.DeepEqual(before, withRelated) {
		t.Fatalf("related changed the exact page: %v vs %v", before, withRelated)
	}
	next := api(query + "&related=1&cursor=" + url.QueryEscape(before["next_cursor"].(string)))
	check(next, "offers", otherExact)
	if next["next_cursor"] != nil || next["related_offers"] != nil {
		t.Fatalf("unexpected results on final page: %v", next)
	}

	const category = "category=email-newsletter&trust=verified"
	filtered := api(category)
	check(filtered, "offers", exact)
	if filtered["related_offers"] != nil {
		t.Fatalf("category was silently relaxed: %v", filtered)
	}
	page, _ := doJSON(t, r, http.MethodGet, "/related-market?"+category, "", nil)
	if html := page.Body.String(); !strings.Contains(html, "Explore related categories") ||
		!strings.Contains(html, `name="trust" value="verified"`) || strings.Contains(html, "Traffic Desk") {
		t.Fatalf("unexpected default HTML: %s", html)
	}
	page, _ = doJSON(t, r, http.MethodGet, "/related-market?"+category+"&related=1", "", nil)
	if html := page.Body.String(); !strings.Contains(html, "Email Marketing Editor") || !strings.Contains(html, "Traffic Desk") ||
		!strings.Contains(html, relatedOfferReason) || strings.Contains(html, "Campaign Planner") || strings.Contains(html, "Unlisted Traffic Tool") {
		t.Fatalf("unexpected related HTML: %s", html)
	}

	newsletter := add("Newsletter Tools", "email-newsletter", "verified", "listed")
	const newsletterQuery = "q=newsletter+tools&trust=verified"
	newsletterResults := api(newsletterQuery + "&related=1")
	check(newsletterResults, "offers", newsletter)
	foundRelated := false
	for _, row := range newsletterResults["related_offers"].([]any) {
		switch row.(map[string]any)["offer_id"] {
		case newsletter:
			t.Fatal("the exact newsletter offer also appeared in related results")
		case related:
			foundRelated = true
		}
	}
	if !foundRelated {
		t.Fatalf("expected a related offer for the newsletter topic: %v", newsletterResults)
	}
	delete(newsletterResults, "related_offers")
	if exactOnly := api(newsletterQuery); !reflect.DeepEqual(newsletterResults, exactOnly) {
		t.Fatalf("related changed the exact newsletter results: %v vs %v", newsletterResults, exactOnly)
	}
	if unrelated := api("q=newslettermaker+tools&related=1")["related_offers"].([]any); len(unrelated) != 0 {
		t.Fatalf("matched a topic inside a word: %v", unrelated)
	}

	team := add("Team Metrics", "analytics", "verified", "listed")
	if _, err := db.Pool.Exec(ctx, `UPDATE products p SET
		audience_tags=CASE WHEN o.id=$3 THEN ARRAY['Teams'] ELSE ARRAY['Solo Creators'] END,
		pricing_kind=CASE WHEN o.id=$4 THEN 'fixed' ELSE 'free' END,
		pricing_amount_minor=CASE WHEN o.id=$4 THEN 501 END,
		pricing_currency=CASE WHEN o.id=$4 THEN 'USD' ELSE '' END
		FROM offers o WHERE p.id=o.product_id AND o.id IN ($1,$2,$3,$4)`, exact, related, team, otherExact); err != nil {
		t.Fatal(err)
	}
	const budget = category + "&audience=solo+creators&price_max_minor=500&currency=USD"
	withBudget := api(budget + "&related=1")
	check(withBudget, "offers", exact)
	check(withBudget, "related_offers", related)
	delete(withBudget, "related_offers")
	if exactOnly := api(budget); !reflect.DeepEqual(withBudget, exactOnly) {
		t.Fatalf("related changed buyer-filtered exact results: %v vs %v", withBudget, exactOnly)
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
