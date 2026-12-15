package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allagio-api/internal/database"
	"allagio-api/internal/dcp"
	"allagio-api/internal/seedcatalog"

	"github.com/gin-gonic/gin"
)

func TestAgentSearchNewsletterToolsHasListingTrust(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	days := 30
	older := 10
	programs := []seedcatalog.Program{
		{
			ID: "kit-affiliate", Programma: "Kit Partner Program", Category: "newsletter tools", Status: "verified",
			PayoutQuote: "Earn 30% recurring. The cookie lasts 30 days.", CookieDays: &days,
			Fonte: "https://kit.example/affiliates", ApplyURL: "https://kit.example/affiliates", LastChecked: "2026-11-01",
		},
		{
			ID: "old-newsletter", Programma: "Old Notes", Category: "newsletter tools", Status: "joined",
			PayoutQuote: "Earn 10% of sales. Cookie 10 days.", CookieDays: &older, ReferralLink: "https://example.com/r/old-notes",
			Fonte: "https://old.example/affiliates", ApplyURL: "https://old.example/affiliates", LastChecked: "2020-01-01",
		},
	}
	if _, err := seedcatalog.Apply(context.Background(), db, programs, true); err != nil {
		t.Fatal(err)
	}
	r := publicOfferRouter(db)
	rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?q=newsletter+tools", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("search %d %s", rec.Code, rec.Body.String())
	}
	offers, _ := body["offers"].([]interface{})
	if len(offers) != 2 {
		t.Fatalf("offers %#v", body["offers"])
	}
	if offers[0].(map[string]interface{})["listing_trust"] != "joined" {
		t.Fatalf("sort %#v", offers[0])
	}
	if offers[1].(map[string]interface{})["listing_trust"] != "unverified" {
		t.Fatalf("second %#v", offers[1])
	}
	assertOfferCards(t, rec.Body.Bytes())
	for _, raw := range offers {
		item := raw.(map[string]interface{})
		if _, ok := item["referral_link"]; ok {
			t.Fatal("public result includes a referral link")
		}
		if _, ok := item["logo"]; ok {
			t.Fatal("public result includes a logo")
		}
		name, _ := item["product_name"].(string)
		if strings.Contains(strings.ToLower(name), "partner") {
			t.Fatalf("name %q", name)
		}
		if strings.Contains(strings.ToLower(item["terms"].(string)), "https://example.com/r/") {
			t.Fatal("terms include the referral link")
		}
	}
	if offers[1].(map[string]interface{})["product_name"] != "Kit Program" {
		t.Fatalf("name %v", offers[1].(map[string]interface{})["product_name"])
	}

	srv := httptest.NewServer(r)
	defer srv.Close()
	found, err := dcp.CallTool(&dcp.Client{BaseURL: srv.URL, HTTP: srv.Client()}, "browse_offers", map[string]interface{}{"q": "newsletter tools"})
	if err != nil {
		t.Fatal(err)
	}
	mcpOffers, _ := found["offers"].([]interface{})
	if len(mcpOffers) != 2 {
		t.Fatalf("mcp %#v", found)
	}
	encoded, err := json.Marshal(found)
	if err != nil {
		t.Fatal(err)
	}
	assertOfferCards(t, encoded)
}

func TestVerifiedTrustFilterIsEmpty(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	days := 14
	if _, err := seedcatalog.Apply(context.Background(), db, []seedcatalog.Program{{
		ID: "jasper-marketing-affiliate", Programma: "Jasper Marketing Affiliate Program", Status: "verified",
		PayoutQuote: "twenty-five percent (25%) during twelve (12) months and fourteen (14) days", CookieDays: &days,
		Fonte: "https://www.jasper.ai/legal/affiliates", ApplyURL: "https://www.jasper.ai/legal/affiliates", LastChecked: "2026-10-01",
	}}, true); err != nil {
		t.Fatal(err)
	}
	r := publicOfferRouter(db)
	rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?trust=verified", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("verified filter %d %s", rec.Code, rec.Body.String())
	}
	offers, _ := body["offers"].([]interface{})
	if len(offers) != 0 {
		t.Fatalf("verified rows %#v", body)
	}
	rec, body = doJSON(t, r, http.MethodGet, "/v1/offers?trust=nope", "", nil)
	if rec.Code != http.StatusBadRequest || body["code"] != "trust_unknown" {
		t.Fatalf("unknown trust %d %#v", rec.Code, body)
	}
}

func TestImportTwiceLeavesRowCount(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	programs, err := seedcatalog.ParseFile(filepath.Join(repoRoot(t), "allagio-api", "internal", "seedcatalog", "testdata", "affiliate-programs.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	before := countRows(t, db, `SELECT COUNT(*) FROM offers`)
	dry, err := seedcatalog.Apply(context.Background(), db, programs, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dry.Text(false), "dry-run\n") || dry.Create == 0 {
		t.Fatalf("dry-run %#v", dry)
	}
	if countRows(t, db, `SELECT COUNT(*) FROM offers`) != before {
		t.Fatal("dry-run wrote rows")
	}
	wrote, err := seedcatalog.Apply(context.Background(), db, programs, true)
	if err != nil {
		t.Fatal(err)
	}
	if wrote.Create == 0 || wrote.Claims == 0 {
		t.Fatalf("write %#v", wrote)
	}
	count := countRows(t, db, `SELECT COUNT(*) FROM offers`)
	again, err := seedcatalog.Apply(context.Background(), db, programs, true)
	if err != nil {
		t.Fatal(err)
	}
	if again.Create != 0 || countRows(t, db, `SELECT COUNT(*) FROM offers`) != count {
		t.Fatalf("second write create=%d count %d want %d", again.Create, countRows(t, db, `SELECT COUNT(*) FROM offers`), count)
	}
	if countRows(t, db, `SELECT COUNT(*) FROM offers WHERE seed_program_id IN ('yoast-affiliate-waitlist','bunny-affiliate','colossyan-affiliate')`) != 0 {
		t.Fatal("skipped program was stored")
	}
	var withheldText, withheldSource string
	if err := db.Pool.QueryRow(context.Background(), `SELECT commission_text, commission_source FROM offers WHERE seed_program_id='pawns-affiliate'`).Scan(&withheldText, &withheldSource); err != nil {
		t.Fatal(err)
	}
	if withheldText != "" || withheldSource == "" {
		t.Fatalf("pawns text %q source %q", withheldText, withheldSource)
	}
	var joinedTrust, joinedReferral string
	if err := db.Pool.QueryRow(context.Background(), `SELECT listing_trust, referral_link FROM offers WHERE seed_program_id='elevenlabs-creator-affiliate'`).Scan(&joinedTrust, &joinedReferral); err != nil {
		t.Fatal(err)
	}
	if joinedTrust != "joined" || joinedReferral != "" {
		t.Fatalf("elevenlabs trust %s referral %q", joinedTrust, joinedReferral)
	}
	var trust, referral string
	if err := db.Pool.QueryRow(context.Background(), `SELECT listing_trust, referral_link FROM offers WHERE seed_program_id='jasper-marketing-affiliate'`).Scan(&trust, &referral); err != nil {
		t.Fatal(err)
	}
	if trust != "unverified" || referral != "" {
		t.Fatalf("jasper trust %s referral %q", trust, referral)
	}
}

func TestJoinedListingStaysOnVictorProperties(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	days := 90
	program := seedcatalog.Program{
		ID: "elevenlabs-creator-affiliate", Programma: "ElevenLabs Creator Affiliate Program", Status: "joined",
		PayoutQuote: "Earn up to 22% in commissions over 12 months from qualifying subscriptions. Cookies last for 90 days.",
		CookieDays:  &days, ReferralLink: "https://example.com/r/elevenlabs",
		Fonte: "https://elevenlabs.io/affiliates", ApplyURL: "https://elevenlabs.io/affiliates", LastChecked: "2026-10-01",
	}
	if _, err := seedcatalog.Apply(context.Background(), db, []seedcatalog.Program{program}, true); err != nil {
		t.Fatal(err)
	}
	var offerID, trust, referral string
	if err := db.Pool.QueryRow(context.Background(), `SELECT id, listing_trust, referral_link FROM offers WHERE seed_program_id=$1`, program.ID).Scan(&offerID, &trust, &referral); err != nil {
		t.Fatal(err)
	}
	if trust != "joined" || referral != program.ReferralLink {
		t.Fatalf("stored %s %q", trust, referral)
	}
	r := publicOfferRouter(db)
	_, body := doJSON(t, r, http.MethodGet, "/v1/offers", "", nil)
	for _, raw := range body["offers"].([]interface{}) {
		item := raw.(map[string]interface{})
		if strings.Contains(recTerms(item), "example.com/r/elevenlabs") {
			t.Fatal("public card shows the referral link")
		}
	}
	t.Setenv("ALLAGIO_VICTOR_DOMAINS", "")
	siteID := createTestSite(t, db, "victor-site-key", "notes.example", "Notes")
	market := newAttributionRouter(db)
	rec, join := doSiteJSON(t, market, http.MethodPost, "/v1/marketplace/offers/"+offerID+"/join", "victor-site-key", nil)
	if rec.Code != http.StatusForbidden || join["code"] != "victor_property_only" {
		t.Fatalf("join off-property %d %#v", rec.Code, join)
	}
	t.Setenv("ALLAGIO_VICTOR_DOMAINS", "notes.example")
	modes := database.StepModes{SiteSignup: database.ModeAuto, OfferMatch: database.ModeAuto, PlacementPublish: database.ModeAuto, LinkChange: database.ModeAuto, Payout: database.ModeAuto, Share: database.ModeAuto, Revoke: database.ModeAuto}
	if err := db.SaveStepModes(context.Background(), "", siteID, modes); err != nil {
		t.Fatal(err)
	}
	rec, join = doSiteJSON(t, market, http.MethodPost, "/v1/marketplace/offers/"+offerID+"/join", "victor-site-key", nil)
	if rec.Code != http.StatusOK || join["tracking_code"] == "" {
		t.Fatalf("join on property %d %#v", rec.Code, join)
	}
}

func TestMakerListClaimsUnverifiedListing(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	days := 30
	if _, err := seedcatalog.Apply(context.Background(), db, []seedcatalog.Program{{
		ID: "kit-affiliate", Programma: "Kit", Category: "newsletter tools", Status: "verified_not_approved",
		PayoutQuote: "Earn 30% recurring. The cookie lasts 30 days.", CookieDays: &days,
		Fonte: "https://kit.example/affiliates", ApplyURL: "https://kit.example/affiliates", LastChecked: "2026-10-01",
	}}, true); err != nil {
		t.Fatal(err)
	}
	_, makerKey := createTestMaker(t, db)
	r := newMakerRouter(db)
	_, product := doJSON(t, r, http.MethodPost, "/v1/maker/products", makerKey, map[string]interface{}{
		"name": "Kit", "website_url": "https://kit.example", "product_type": "saas", "primary_category": "newsletter",
	})
	productID, _ := product["id"].(string)
	if productID == "" {
		t.Fatalf("product %#v", product)
	}
	_, offer := doJSON(t, r, http.MethodPost, "/v1/maker/offers", makerKey, map[string]interface{}{
		"product_id": productID, "commission_type": "percentage", "commission_value": 30,
	})
	offerID, _ := offer["id"].(string)
	if offer["listing_trust"] != "verified" {
		t.Fatalf("maker create %#v", offer)
	}
	markProductReady(t, db, productID)
	rec, submit := doJSON(t, r, http.MethodPost, "/v1/maker/offers/"+offerID+"/submit", makerKey, nil)
	if rec.Code != http.StatusOK || submit["status"] != "listed" {
		t.Fatalf("submit %d %#v", rec.Code, submit)
	}
	var trust string
	if err := db.Pool.QueryRow(context.Background(), `SELECT listing_trust FROM offers WHERE seed_program_id='kit-affiliate'`).Scan(&trust); err != nil {
		t.Fatal(err)
	}
	if trust != "verified" {
		t.Fatalf("claim left trust %s", trust)
	}
	public := publicOfferRouter(db)
	rec, body := doJSON(t, public, http.MethodGet, "/v1/offers?trust=verified", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	offers, _ := body["offers"].([]interface{})
	if len(offers) != 2 {
		t.Fatalf("verified search %#v", body)
	}
	assertOfferCards(t, rec.Body.Bytes())
	for _, raw := range offers {
		if raw.(map[string]interface{})["listing_trust"] != "verified" {
			t.Fatalf("verified search %#v", raw)
		}
	}
	rec, listed := doJSON(t, r, http.MethodGet, "/v1/maker/offers", makerKey, nil)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rows, _ := listed["offers"].([]interface{})
	if len(rows) == 0 || rows[0].(map[string]interface{})["listing_trust"] != "verified" {
		t.Fatalf("maker offer %#v", listed)
	}
	assertOfferCards(t, rec.Body.Bytes())
}

func TestSharedPortalClaimDoesNotFlipOtherProgram(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	programs := []seedcatalog.Program{
		{
			ID: "acme-ps", Programma: "Acme", Status: "verified_not_approved",
			PayoutQuote: "Earn 20% of sales.",
			Fonte:       "https://market.partnerstack.com/page/acme",
			ApplyURL:    "https://market.partnerstack.com/page/acme",
			LastChecked: "2026-10-01",
		},
		{
			ID: "beta-ps", Programma: "Beta", Status: "verified_not_approved",
			PayoutQuote: "Earn 25% of sales.",
			Fonte:       "https://market.partnerstack.com/page/beta",
			ApplyURL:    "https://market.partnerstack.com/page/beta",
			LastChecked: "2026-10-01",
		},
		{
			ID: "kit-brand", Programma: "Kit", Status: "verified_not_approved",
			PayoutQuote: "Earn 30% of sales.",
			Fonte:       "https://kit.example/affiliates",
			ApplyURL:    "https://kit.example/affiliates",
			LastChecked: "2026-10-01",
		},
	}
	if _, err := seedcatalog.Apply(context.Background(), db, programs, true); err != nil {
		t.Fatal(err)
	}
	_, makerKey := createTestMaker(t, db)
	r := newMakerRouter(db)
	submitListing := func(name, website string) {
		t.Helper()
		_, product := doJSON(t, r, http.MethodPost, "/v1/maker/products", makerKey, map[string]interface{}{
			"name": name, "website_url": website, "product_type": "saas", "primary_category": "tools",
		})
		productID, _ := product["id"].(string)
		if productID == "" {
			t.Fatalf("product %#v", product)
		}
		_, offer := doJSON(t, r, http.MethodPost, "/v1/maker/offers", makerKey, map[string]interface{}{
			"product_id": productID, "commission_type": "percentage", "commission_value": 20,
		})
		offerID, _ := offer["id"].(string)
		markProductReady(t, db, productID)
		rec, submit := doJSON(t, r, http.MethodPost, "/v1/maker/offers/"+offerID+"/submit", makerKey, nil)
		if rec.Code != http.StatusOK || submit["status"] != "listed" {
			t.Fatalf("submit %s %d %#v", name, rec.Code, submit)
		}
	}
	trustOf := func(id string) string {
		t.Helper()
		var trust string
		if err := db.Pool.QueryRow(context.Background(), `SELECT listing_trust FROM offers WHERE seed_program_id=$1`, id).Scan(&trust); err != nil {
			t.Fatal(err)
		}
		return trust
	}
	submitListing("Portal", "https://market.partnerstack.com")
	if trustOf("acme-ps") != "unverified" || trustOf("beta-ps") != "unverified" {
		t.Fatal("portal host alone verified a program")
	}
	submitListing("Acme", "https://market.partnerstack.com/page/acme")
	if trustOf("acme-ps") != "verified" {
		t.Fatal("program A was not claimed")
	}
	if trustOf("beta-ps") != "unverified" {
		t.Fatal("program B on partnerstack was claimed with program A")
	}
	submitListing("Kit", "https://kit.example")
	if trustOf("kit-brand") != "verified" {
		t.Fatal("brand domain did not claim its listing")
	}
	if trustOf("beta-ps") != "unverified" {
		t.Fatal("brand claim flipped the other portal program")
	}
}

func TestListingTrustIsDocumented(t *testing.T) {
	for _, body := range []string{llmsBody(), llmsFullDocument(), mcpDoc} {
		for _, needle := range []string{"listing_trust", "trust_unknown", "trust=verified", "commission_text", "commission_source", "next_cursor", "cursor_invalid", "cursor_filter"} {
			if !strings.Contains(body, needle) {
				t.Fatal(needle)
			}
		}
	}
	sawBrowse := false
	sawMarket := false
	for _, tool := range dcp.AllTools() {
		switch tool.Name {
		case "browse_offers":
			sawBrowse = strings.Contains(tool.Description, "listing_trust") && strings.Contains(tool.Description, "trust_unknown") && strings.Contains(tool.Description, "next_cursor") && strings.Contains(tool.Description, "cursor_invalid") && strings.Contains(tool.Description, "cursor_filter")
		case "list_marketplace_offers":
			sawMarket = strings.Contains(tool.Description, "listing_trust") && strings.Contains(tool.Description, "trust_unknown")
		case "list_offers", "list_listings":
			if !strings.Contains(tool.Description, "listing_trust") {
				t.Fatal(tool.Name)
			}
		}
	}
	if !sawBrowse || !sawMarket {
		t.Fatal("mcp tool description")
	}
}

func TestMigration069ExistingMakerOfferIsVerified(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "UTC", "068_product_listed.sql")
	defer cleanup()
	ctx := context.Background()
	var makerID, productID, offerID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO makers (api_key_hash, api_key_prefix, email, name) VALUES ('069hash069hash069hash069hash069hash069hash069hash069hash069','069hash','maker069@example.com','Maker') RETURNING id`).Scan(&makerID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products (maker_id, name, website_url, product_type) VALUES ($1,'Widget','https://widget.example','software') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO offers (product_id, commission_type, commission_value, landing_url) VALUES ($1,'percentage',20,'https://widget.example') RETURNING id`, productID).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "migrations", "069_listing_trust.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	var trust, nullable string
	if err := db.Pool.QueryRow(ctx, `SELECT listing_trust FROM offers WHERE id=$1`, offerID).Scan(&trust); err != nil {
		t.Fatal(err)
	}
	if trust != "verified" {
		t.Fatalf("existing maker offer trust %s", trust)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns WHERE table_name='offers' AND column_name='listing_trust'`).Scan(&nullable); err != nil {
		t.Fatal(err)
	}
	if nullable != "NO" {
		t.Fatalf("listing_trust nullable %s", nullable)
	}
	var columnDefault, bareTrust string
	if err := db.Pool.QueryRow(ctx, `SELECT column_default FROM information_schema.columns WHERE table_name='offers' AND column_name='listing_trust'`).Scan(&columnDefault); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(columnDefault, "'unverified'") {
		t.Fatalf("listing_trust default %s", columnDefault)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO offers (product_id, commission_type, commission_value, landing_url, last_checked, source_url) VALUES ($1,'percentage',10,'https://widget.example','2026-01-01','https://widget.example/program') RETURNING listing_trust`, productID).Scan(&bareTrust); err != nil {
		t.Fatal(err)
	}
	if bareTrust != "unverified" {
		t.Fatalf("insert without listing_trust stored %s", bareTrust)
	}
	_, err = db.Pool.Exec(ctx, `INSERT INTO offers (product_id, commission_type, commission_value, landing_url, listing_trust, seed_program_id) VALUES ($1,'percentage',10,'https://widget.example','unverified','missing-source')`, productID)
	if err == nil {
		t.Fatal("unverified row without last_checked and source_url was stored")
	}
}

func publicOfferRouter(db *database.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	entry := &AgentEntry{DB: db}
	r.GET("/v1/offers", entry.PublicOffers)
	r.GET("/v1/offers/:id", entry.PublicOffer)
	return r
}

func assertOfferCards(t *testing.T, raw []byte) {
	t.Helper()
	var payload struct {
		Offers []map[string]any `json:"offers"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Offers) == 0 {
		t.Fatal("search returned no offers")
	}
	if strings.Contains(string(raw), `"listing_trust":null`) || strings.Contains(string(raw), `"last_checked":null`) || strings.Contains(string(raw), `"source_url":null`) {
		t.Fatalf("null card field: %s", raw)
	}
	for _, item := range payload.Offers {
		trust, _ := item["listing_trust"].(string)
		if trust == "" {
			t.Fatalf("empty listing_trust %#v", item)
		}
		for _, key := range []string{"last_checked", "source_url", "commission_text", "commission_source", "apply_url"} {
			if _, ok := item[key]; !ok {
				t.Fatalf("missing %s", key)
			}
			if item[key] == nil {
				t.Fatalf("null %s", key)
			}
		}
		if _, ok := item["commission_quote"]; ok {
			t.Fatal("commission_quote is not the card field")
		}
		if trust == "unverified" || trust == "joined" {
			if item["last_checked"] == "" || item["source_url"] == "" {
				t.Fatalf("seed row missing source %#v", item)
			}
		}
	}
}

func recTerms(item map[string]interface{}) string {
	terms, _ := item["terms"].(string)
	return terms
}
