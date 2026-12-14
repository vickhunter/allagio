package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"affilio-api/internal/middleware"

	"github.com/gin-gonic/gin"
)

func TestItalianCatalogPlacementAndRefusalDetails(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	id := insertPublisherMaker(t, db)
	key := "synthetic-italian-site-key"
	siteID := createTestSite(t, db, key, "publisher.example.com", "Tutorials")
	host, ownerRouter, _ := hostedTestServer(t, db)
	r := gin.New()
	owner, cookie := testOwnerSession(t, host, "synthetic-italian-owner", "italian-owner@example.test")
	if _, err := db.Pool.Exec(ctx, "UPDATE owners SET site_id=$1 WHERE id=$2", siteID, owner.ID); err != nil {
		t.Fatal(err)
	}
	product, offer := insertPublisherOffer(t, db, id, "none", "quoted", "USD", "Northwind Compute", []string{"developer tools", "hosting", "containers", "deploy"})
	if _, err := db.Pool.Exec(ctx, `UPDATE products SET primary_category='developer tools', tagline='Deploy containers with developer tools for hosting' WHERE id=$1`, product); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE offers SET listing_trust='unverified', seed_program_id='example-catalog-fixture',
source_url='https://catalog.example.test/example', last_checked=CURRENT_DATE, commission_text='Synthetic catalog terms' WHERE id=$1`, offer); err != nil {
		t.Fatal(err)
	}
	badProduct, badOffer := insertPublisherOffer(t, db, id, "none", "percentage", "USD", "Northwind Quilts", []string{"sewing", "quilts", "patterns"})
	if _, err := db.Pool.Exec(ctx, `UPDATE products SET primary_category='sewing', tagline='Sew colourful fabric quilts' WHERE id=$1`, badProduct); err != nil {
		t.Fatal(err)
	}
	h := &PlacementsHandler{DB: db, RequireVerifiedConnection: true}
	site := r.Group("/v1", middleware.APIKeyAuth(db, nil))
	site.POST("/placements", h.Prepare)
	r.POST("/v1/revenue/opportunities", h.Find)
	site.POST("/placements/:id/commit", h.Commit)
	site.POST("/placements/:id/receipt", h.RecordReceipt)
	r.GET("/v1/go/:code", (&RedirectsHandler{DB: db, HomeURL: host.BaseURL + "/"}).Go)
	draft := "Come distribuire un server MCP: questi strumenti per sviluppatori permettono di ospitare contenitori. Configura il servizio e distribuisci il server."
	surface := "https://publisher.example.com/guida"
	copy := "Per ospitare il servizio, considera Northwind Compute."
	prepare := func(offerID string) (map[string]any, int) {
		rec, body := doSiteJSON(t, r, http.MethodPost, "/v1/placements", key, gin.H{
			"offer_id": offerID, "surface_url": surface, "context": draft, "copy": copy,
		})
		return body, rec.Code
	}
	refusal := func(offerID, wantTerm string) {
		t.Helper()
		body, code := prepare(offerID)
		_, score := body["score"].(float64)
		threshold, thresholdOK := body["threshold"].(float64)
		if code != http.StatusConflict || body["reason"] != "offer_ineligible" || !score || !thresholdOK || threshold <= 0 ||
			!strings.Contains(mustJSON(body), wantTerm) || body["message"] == "" {
			t.Errorf("refused %s: %d %v", wantTerm, code, body)
		}
	}
	refusal(offer, "listing_trust")
	refusal(badOffer, "category")
	h.TestCatalogPlacements = true
	for i := 0; i < 5; i++ {
		product, _ := insertPublisherOffer(t, db, id, "none", "percentage", "USD", fmt.Sprintf("Deploy Containers %d", i), []string{"deploy", "containers", "hosting"})
		if _, err := db.Pool.Exec(ctx, `UPDATE products SET primary_category='hosting', tagline='Deploy containers' WHERE id=$1`, product); err != nil {
			t.Fatal(err)
		}
	}
	search, results := postJSON(t, r, http.MethodPost, "/v1/revenue/opportunities", gin.H{"context": draft}, nil)
	ranked, _ := results["opportunities"].([]any)
	if search.Code != http.StatusOK || results["status"] != "matched" || len(ranked) != 5 || strings.Contains(search.Body.String(), offer) {
		t.Fatalf("unnamed search should return only the five stronger offers: %d %s", search.Code, search.Body)
	}
	rejected, rejectedCode := prepare(badOffer)
	suggestions, _ := rejected["suggested"].([]any)
	score, scoreOK := rejected["score"].(float64)
	threshold, thresholdOK := rejected["threshold"].(float64)
	missing, _ := rejected["missing_terms"].([]any)
	if rejectedCode != http.StatusConflict || rejected["reason"] != "offer_ineligible" || !scoreOK || !thresholdOK || score >= threshold || len(missing) == 0 || len(suggestions) != len(ranked) {
		t.Errorf("below-threshold refusal: %d %v", rejectedCode, rejected)
	} else {
		for i, suggestion := range suggestions {
			got := suggestion.(map[string]any)
			want := ranked[i].(map[string]any)
			if got["offer_id"] != want["offer_id"] || got["product_name"] != want["product_name"] || got["score"] != want["relevance"] {
				t.Errorf("suggestion %d: %v, want %v", i, got, want)
			}
		}
	}
	body, code := prepare(offer)
	if code != http.StatusCreated {
		t.Fatalf("Italian match: %d %v", code, body)
	}
	p := body["placement"].(map[string]any)
	placementID := p["id"].(string)
	rec := ownerJSON(t, host, ownerRouter, cookie, owner.CSRF, http.MethodPost, "/owner/placements/"+placementID+"/approve", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("owner approval: %d %s", rec.Code, rec.Body)
	}
	commitPath := "/v1/placements/" + placementID + "/commit"
	h.TestCatalogPlacements = false
	rec, _ = doSiteJSON(t, r, http.MethodPost, commitPath, key, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("test commit outside test mode: %d %s", rec.Code, rec.Body)
	}
	h.TestCatalogPlacements = true
	rec, committed := doSiteJSON(t, r, http.MethodPost, commitPath, key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body)
	}
	receipt := committed["placement"].(map[string]any)["receipt"].(map[string]any)
	link := receipt["tracked_link"].(string)
	if receipt["test"] != true || countRows(t, db, "SELECT count(*) FROM campaigns") != 0 {
		t.Fatalf("test receipt or campaign: %v", receipt)
	}
	rec, _ = doSiteJSON(t, r, http.MethodPost, "/v1/placements/"+placementID+"/receipt", key, gin.H{
		"surface_url": surface, "published_text": copy + "\n" + p["disclosure"].(string) + "\n" + link,
		"evidence": "Synthetic local publication evidence",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "publisher_reported") {
		t.Fatalf("receipt: %d %s", rec.Code, rec.Body)
	}
	rec, _ = postJSON(t, r, http.MethodGet, link, nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Test placement") {
		t.Fatalf("test link: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}
