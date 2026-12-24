package handlers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"affilio-api/internal/middleware"
	"affilio-api/internal/seedcatalog"
	"affilio-api/internal/services"
)

func TestMakerListingIsVerifiedOnlyAfterDomainProof(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	if _, err := seedcatalog.Apply(context.Background(), db, []seedcatalog.Program{{
		ID: "kit-affiliate", Programma: "Kit", Status: "verified_not_approved", PayoutQuote: "Earn 30% recurring.",
		Fonte: "https://kit.example/affiliates", ApplyURL: "https://kit.example/affiliates", LastChecked: "2026-10-01",
	}}, true); err != nil {
		t.Fatal(err)
	}

	served := ""
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/offer-rails.txt" || served == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(served))
	}))
	defer page.Close()
	var dialed []string
	assessments := &AssessmentsHandler{
		DB:     db,
		Engine: &services.ReadinessEngine{AllowPrivateHosts: true, Client: &http.Client{Timeout: time.Second}},
		Fetch: verificationFetcher(page, &dialed, func(string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("203.0.113.50")}, nil
		}),
	}
	_, makerKey := createTestMaker(t, db)
	r := newMakerRouter(db)
	r.POST("/proof/:id", middleware.MakerKeyAuth(db), assessments.Assess)

	_, product := doJSON(t, r, http.MethodPost, "/v1/maker/products", makerKey, map[string]any{"name": "Kit", "website_url": "https://kit.example"})
	productID, _ := product["id"].(string)
	verification, _ := product["verification"].(map[string]any)
	token, _ := verification["file_body"].(string)
	if verification["verified"] != false || len(token) != 48 || verification["file_url"] != "https://kit.example/.well-known/offer-rails.txt" {
		t.Fatalf("product verification %#v", verification)
	}

	createOffer := func(landing string) string {
		t.Helper()
		_, offer := doJSON(t, r, http.MethodPost, "/v1/maker/offers", makerKey, map[string]any{
			"product_id": productID, "commission_type": "percentage", "commission_value": 30, "landing_url": landing,
		})
		id, _ := offer["id"].(string)
		if offer["listing_trust"] != "unverified" {
			t.Fatalf("offer before proof %#v", offer)
		}
		return id
	}
	sameHost := createOffer("HTTPS://www.Kit.example:443/buy")
	otherHost := createOffer("https://elsewhere.example/buy")
	lookalike := createOffer("https://kit.example.elsewhere.example/buy")
	trust := func(offerID string) any {
		t.Helper()
		_, offer := doJSON(t, r, http.MethodGet, "/v1/maker/offers/"+offerID, makerKey, nil)
		return offer["listing_trust"]
	}
	seedTrust := func() string {
		t.Helper()
		var out string
		if err := db.Pool.QueryRow(context.Background(), `SELECT listing_trust FROM offers WHERE seed_program_id='kit-affiliate'`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	assess := func(want bool) {
		t.Helper()
		rec, body := doJSON(t, r, http.MethodPost, "/proof/"+productID, makerKey, nil)
		verification, _ := body["verification"].(map[string]any)
		if rec.Code != http.StatusOK || verification["verified"] != want {
			t.Fatalf("assess %d %#v, want verified %v", rec.Code, verification, want)
		}
	}

	markProductReady(t, db, productID)
	if rec, _ := doJSON(t, r, http.MethodPost, "/v1/maker/offers/"+sameHost+"/submit", makerKey, nil); rec.Code != http.StatusOK {
		t.Fatalf("submit without proof %d %s", rec.Code, rec.Body.String())
	}
	if trust(sameHost) != "unverified" || seedTrust() != "unverified" {
		t.Fatal("listing without proof became verified")
	}
	served = "another-token"
	assess(false)
	if trust(sameHost) != "unverified" {
		t.Fatal("a wrong token verified the listing")
	}

	served = token
	assess(true)
	if trust(sameHost) != "verified" || trust(otherHost) != "unverified" || trust(lookalike) != "unverified" {
		t.Fatalf("after proof: same %v other %v lookalike %v", trust(sameHost), trust(otherHost), trust(lookalike))
	}
	if seedTrust() != "verified" {
		t.Fatal("proof did not claim the catalog listing")
	}

	doJSON(t, r, http.MethodPatch, "/v1/maker/offers/"+otherHost, makerKey, map[string]any{"landing_url": "https://kit.example/other"})
	if trust(otherHost) != "verified" {
		t.Fatal("moving the landing page to the proved domain did not verify the draft")
	}
	_, renamed := doJSON(t, r, http.MethodPatch, "/v1/maker/products/"+productID, makerKey, map[string]any{"name": "Kit Pro"})
	if renamed["name"] != "Kit Pro" || trust(sameHost) != "verified" {
		t.Fatal("renaming the product dropped its proof")
	}
	_, changed := doJSON(t, r, http.MethodPatch, "/v1/maker/products/"+productID, makerKey, map[string]any{"website_url": "https://elsewhere.example"})
	if verification, _ := changed["verification"].(map[string]any); verification["verified"] != false || trust(sameHost) != "unverified" {
		t.Fatalf("a new website kept the old proof: %#v", changed)
	}
}

func TestMigration077ResetsUnprovedTrust(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "UTC", "076_standing_authority.sql")
	defer cleanup()
	ctx := context.Background()
	var makerID, productID, offerID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO makers (api_key_hash, api_key_prefix, email, name) VALUES ('hash077','hash077','maker077@example.com','Maker') RETURNING id`).Scan(&makerID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products (maker_id, name, website_url, product_type) VALUES ($1,'Widget','https://widget.example','software') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO offers (product_id, commission_type, commission_value, landing_url, listing_trust) VALUES ($1,'percentage',20,'https://widget.example','verified') RETURNING id`, productID).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ file, want string }{
		{"077_product_domain_proof.sql", "unverified"},
		{"down/077_product_domain_proof.sql", "verified"},
		{"077_product_domain_proof.sql", "unverified"},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "migrations", step.file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("%s: %v", step.file, err)
		}
		var trust string
		if err := db.Pool.QueryRow(ctx, `SELECT listing_trust FROM offers WHERE id=$1`, offerID).Scan(&trust); err != nil {
			t.Fatal(err)
		}
		if trust != step.want {
			t.Fatalf("%s left trust %s, want %s", step.file, trust, step.want)
		}
	}
}
