package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
	"affilio-api/internal/seedcatalog"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

const catalogImportToken = "catalog-test-token"

func TestCatalogImportProvidesPlacementMetadata(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	gin.SetMode(gin.TestMode)
	categories, err := seedcatalog.LoadCategoryMap(filepath.Join(orpRepoRoot(t), "catalog", "category-map.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken, Categories: categories})
	const payload = `{"programs":[{"id":"digitalocean-affiliate","name":"Example Compute","vendor":"%s","fonte":"https://compute.example.test/affiliates","last_checked":"2026-12-11","status":"verified"}],"expansion":[]}`
	var productID string
	for _, vendor := range []string{"Example Compute", "Example Cloud", "Example Cloud"} {
		if rec := postCatalog(r, catalogImportToken, "false", fmt.Sprintf(payload, vendor)); rec.Code != http.StatusOK {
			t.Fatalf("import: %d %s", rec.Code, rec.Body)
		}
		var id string
		var terms services.OfferTerms
		if err := db.Pool.QueryRow(context.Background(), `
SELECT p.id, p.name, p.primary_category, p.tagline, p.keywords
FROM products p JOIN offers o ON p.id=o.product_id WHERE o.seed_program_id='digitalocean-affiliate'`).
			Scan(&id, &terms.Name, &terms.Category, &terms.Tagline, &terms.Keywords); err != nil {
			t.Fatal(err)
		}
		if productID != "" && id != productID {
			t.Fatal("re-import created a different product")
		}
		productID = id
		if terms.Category != "Hosting and cloud" || !strings.HasPrefix(terms.Tagline, vendor) || len(terms.Keywords) == 0 {
			t.Fatalf("missing product metadata: %+v", terms)
		}
		for _, article := range []string{
			"Deploy an MCP server with cloud hosting. Run containers on cloud infrastructure.",
			"Come distribuire un server MCP: questi strumenti per sviluppatori permettono di ospitare contenitori. Configura il servizio e distribuisci il server.",
		} {
			score, missing := services.PlacementFit(services.PlacementProfile(article), terms)
			if score <= services.RelevanceFloor {
				t.Errorf("score %d for %q, missing %v", score, article, missing)
			}
		}
	}
}

const catalogImportBody = `{"programs":[
  {"id":"d192-a","programma":"Example A","fonte":"https://a.example/affiliates","apply_url":"https://a.example/affiliates","last_checked":"2026-12-11","status":"verified","payout_quote":"Example only: 10%."},
  {"id":"d192-b","programma":"Example B","fonte":"https://b.example/affiliates","apply_url":"https://b.example/affiliates","last_checked":"2026-12-11","status":"verified","payout_quote":"Example only: 20%."}
],"expansion":[]}`

const catalogReferralBody = `{"programs":[],"expansion":[
  {"id":"d192-keep","programma":"Example Keep","vendor":"Example","brand_domain":"keep.example","category":"ai-video","source_url":"https://keep.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-11","apply_url":"https://keep.example/affiliates"},
  {"id":"d192-ref","programma":"Example Ref","vendor":"Example","brand_domain":"ref.example","category":"ai-video","source_url":"https://ref.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-11","apply_url":"https://ref.example/affiliates?ref=abc"}
]}`

func TestCatalogImportUnauthReturns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	missing := postCatalog(r, "", "", catalogImportBody)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing bearer status %d body %s", missing.Code, missing.Body.String())
	}
	if strings.Contains(missing.Body.String(), catalogImportToken) {
		t.Fatal("response contains the token")
	}
	wrong := postCatalog(r, "not-the-token", "", catalogImportBody)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer status %d", wrong.Code)
	}
	var audits int
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM catalog_import_audits`).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 0 {
		t.Fatalf("unauth wrote %d audit rows", audits)
	}
}

func TestCatalogImportDisabledReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{Token: ""})
	rec := postCatalog(r, catalogImportToken, "", catalogImportBody)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestCatalogImportDryRunWritesNoOffers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	rec := postCatalog(r, catalogImportToken, "", catalogImportBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["dry_run"] != true {
		t.Fatalf("dry_run %#v", body["dry_run"])
	}
	if body["created"] != float64(2) {
		t.Fatalf("planned created %#v", body["created"])
	}
	coverage, _ := body["coverage"].(map[string]any)
	none, _ := coverage["none"].(map[string]any)
	if none["total"] != float64(2) {
		t.Fatalf("dry run coverage is not the planned catalog: %#v", body["coverage"])
	}
	if offers := countSeedOffers(t, db); offers != 0 {
		t.Fatalf("dry run stored %d offers", offers)
	}
	var audits int
	var ip string
	var dry bool
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM catalog_import_audits`).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("audit rows %d, want 1", audits)
	}
	if err := db.Pool.QueryRow(context.Background(), `SELECT dry_run, caller_ip FROM catalog_import_audits`).Scan(&dry, &ip); err != nil {
		t.Fatal(err)
	}
	if !dry || ip != "203.0.113.8" {
		t.Fatalf("audit dry_run %v ip %q", dry, ip)
	}
}

func TestCatalogImportWriteThenRewriteCreatesThenZero(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{
		DB:    db,
		Token: catalogImportToken,
		Categories: map[string]string{
			"d192-a": "design",
			"d192-b": "web3",
		},
	})

	first := postCatalog(r, catalogImportToken, "false", catalogImportBody)
	if first.Code != http.StatusOK {
		t.Fatalf("first status %d body %s", first.Code, first.Body.String())
	}
	var firstBody map[string]any
	if err := json.Unmarshal(first.Body.Bytes(), &firstBody); err != nil {
		t.Fatal(err)
	}
	if firstBody["dry_run"] != false || firstBody["created"] != float64(2) {
		t.Fatalf("first response %#v", firstBody)
	}
	if offers := countSeedOffers(t, db); offers != 2 {
		t.Fatalf("stored %d offers, want 2", offers)
	}
	var category string
	if err := db.Pool.QueryRow(context.Background(), `SELECT category FROM offers WHERE seed_program_id='d192-a'`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	if category != "design" {
		t.Fatalf("category %q, want design", category)
	}

	second := postCatalog(r, catalogImportToken, "false", catalogImportBody)
	if second.Code != http.StatusOK {
		t.Fatalf("second status %d body %s", second.Code, second.Body.String())
	}
	var secondBody map[string]any
	if err := json.Unmarshal(second.Body.Bytes(), &secondBody); err != nil {
		t.Fatal(err)
	}
	if secondBody["created"] != float64(0) || secondBody["updated"] != float64(2) {
		t.Fatalf("second response %#v", secondBody)
	}
	if offers := countSeedOffers(t, db); offers != 2 {
		t.Fatalf("stored %d offers after rewrite, want 2", offers)
	}
	var audits int
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM catalog_import_audits`).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("audit rows %d, want 2", audits)
	}
}

func TestCatalogImportReferralExpansionRowIsRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	rec := postCatalog(r, catalogImportToken, "false", catalogReferralBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["created"] != float64(1) || body["rejected"] != float64(1) {
		t.Fatalf("response %#v", body)
	}
	var kept, referred int
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM offers WHERE seed_program_id='d192-keep'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM offers WHERE seed_program_id='d192-ref'`).Scan(&referred); err != nil {
		t.Fatal(err)
	}
	if kept != 1 || referred != 0 {
		t.Fatalf("kept %d referred %d", kept, referred)
	}
	var category string
	if err := db.Pool.QueryRow(context.Background(), `SELECT category FROM offers WHERE seed_program_id='d192-keep'`).Scan(&category); err != nil {
		t.Fatal(err)
	}
	if category != "ai-video" {
		t.Fatalf("category %q", category)
	}
	if strings.Contains(rec.Body.String(), "ref=abc") {
		t.Fatal("response echoes the referral url")
	}
}

func TestCatalogImportCoverageShortfallReportsNotOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	rec := postCatalog(r, catalogImportToken, "", catalogCoverageDocument(map[string]int{"design": 2}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["dry_run"] != true || body["coverage_ok"] != false {
		t.Fatalf("response %#v", body)
	}
	if categoryTotal(body, "design") != 2 {
		t.Fatalf("planned design coverage %#v", body["coverage"])
	}
	if offers := countOffers(t, db); offers != 0 {
		t.Fatalf("shortfall dry run stored %d offers", offers)
	}
}

func TestCatalogImportDryRunFullFixtureCoverageOK(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	counts := map[string]int{}
	for _, slug := range catalogtax.Slugs() {
		counts[slug] = 20
	}
	rec := postCatalog(r, catalogImportToken, "", catalogCoverageDocument(counts))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["dry_run"] != true || body["coverage_ok"] != true {
		t.Fatalf("response %#v", body)
	}
	for _, slug := range catalogtax.Slugs() {
		if total := categoryTotal(body, slug); total != 20 {
			t.Fatalf("category %s total %d, want 20", slug, total)
		}
	}
	if offers := countOffers(t, db); offers != 0 {
		t.Fatalf("full dry run stored %d offers", offers)
	}
}

func TestCatalogImportEmptyOrUnknownBodyReturns400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	MountCatalogImport(r, CatalogImportHandler{DB: db, Token: catalogImportToken})

	bodies := []string{
		``,
		`{}`,
		`{"programs":[]}`,
		`{"programs":[],"expansion":[]}`,
		`{"hello":true}`,
		"{\"id\":\"d192-jsonl\",\"category\":\"ai-video\",\"source_url\":\"https://jsonl.example/a\",\"commission_quote\":\"Example only: 10%.\",\"apply_url\":\"https://jsonl.example/a?ref=abc\",\"last_checked\":\"2026-12-11\"}\n",
	}
	for _, body := range bodies {
		rec := postCatalog(r, catalogImportToken, "false", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q status %d response %s", body, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), catalogImportToken) {
			t.Fatal("response contains the token")
		}
	}
	var stored int
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM offers WHERE seed_program_id LIKE 'd192-%'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Fatalf("invalid bodies stored %d offers", stored)
	}
}

func TestCatalogImportAuditDown(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	down, err := os.ReadFile(filepath.Join("..", "migrations", "down", "072_catalog_import_audit.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), string(down)); err != nil {
		t.Fatal(err)
	}
	var present *string
	if err := db.Pool.QueryRow(context.Background(), `SELECT to_regclass('public.catalog_import_audits')::text`).Scan(&present); err != nil {
		t.Fatal(err)
	}
	if present != nil {
		t.Fatalf("table still present: %v", *present)
	}
}

func postCatalog(r http.Handler, token, dryRun, body string) *httptest.ResponseRecorder {
	target := "/admin/v1/catalog/import"
	if dryRun != "" {
		target += "?dry_run=" + dryRun
	}
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.8:4242"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func catalogCoverageDocument(perSlug map[string]int) string {
	var expansion []map[string]string
	for slug, n := range perSlug {
		for i := 0; i < n; i++ {
			id := "d192-cov-" + slug + "-" + strconv.Itoa(i)
			host := id + ".example"
			expansion = append(expansion, map[string]string{
				"id":               id,
				"programma":        id,
				"brand_domain":     host,
				"category":         slug,
				"source_url":       "https://" + host + "/affiliates",
				"apply_url":        "https://" + host + "/affiliates",
				"commission_quote": "Example only: 10%.",
				"last_checked":     "2026-12-11",
			})
		}
	}
	raw, err := json.Marshal(map[string]any{"programs": []any{}, "expansion": expansion})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func categoryTotal(body map[string]any, slug string) int {
	coverage, _ := body["coverage"].(map[string]any)
	categories, _ := coverage["categories"].([]any)
	for _, item := range categories {
		row, _ := item.(map[string]any)
		if row["slug"] == slug {
			total, _ := row["total"].(float64)
			return int(total)
		}
	}
	return -1
}

func countOffers(t *testing.T, db *database.DB) int {
	t.Helper()
	var n int
	if err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM offers`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countSeedOffers(t *testing.T, db *database.DB) int {
	t.Helper()
	var n int
	err := db.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM offers WHERE seed_program_id IN ('d192-a','d192-b')`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
