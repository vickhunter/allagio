package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestScanSingleCreatesRecommendations(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	siteID := createTestSite(t, db, "test-key", "example.com", "Example Site")
	handler := &ScanHandler{DB: db, Classifier: nil}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/scan/single", func(c *gin.Context) {
		setSiteID(c, siteID)
		handler.ScanSingle(c)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/scan/single", newJSONRequest(t, http.MethodPost, "/scan/single", map[string]interface{}{
		"wp_post_id": 1,
		"title":      "SEO Tools",
		"content":    "We compared Semrush for SEO research and ranking insights.",
		"url":        "https://example.com/seo-tools",
	}))
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	recs, ok := payload["recommendations"].([]interface{})
	if !ok || len(recs) == 0 {
		t.Fatalf("expected recommendations in response: %s", rec.Body.String())
	}
}

func TestRescanKeepsDecidedRecommendations(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	siteID := createTestSite(t, db, "rescan-key", "rescan.example", "Rescan")
	if _, err := db.Pool.Exec(ctx, `UPDATE affiliate_programs SET status='inactive' WHERE slug NOT IN ('semrush', 'ahrefs')`); err != nil {
		t.Fatal(err)
	}
	handler := &ScanHandler{DB: db}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/scan/single", func(c *gin.Context) {
		setSiteID(c, siteID)
		handler.ScanSingle(c)
	})
	scan := func() {
		t.Helper()
		rec, _ := postJSON(t, r, http.MethodPost, "/scan/single", map[string]any{
			"wp_post_id": 1, "title": "SEO Tools", "url": "https://rescan.example/seo",
			"content": "We compared Semrush for SEO research and ranking insights.",
		}, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("scan %d %s", rec.Code, rec.Body.String())
		}
	}
	scan()
	total := countRows(t, db, `SELECT COUNT(*) FROM recommendations`)
	if total != 2 {
		t.Fatalf("first scan left %d recommendations, want 2", total)
	}
	var id string
	if err := db.Pool.QueryRow(ctx, `SELECT r.id::text FROM recommendations r JOIN affiliate_programs p ON p.id=r.program_id WHERE p.slug='semrush'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"approved", "inserted"} {
		if _, err := db.Pool.Exec(ctx, `UPDATE recommendations SET status=$2 WHERE id=$1`, id, status); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	if countRows(t, db, `SELECT COUNT(*) FROM recommendations WHERE id=$1 AND status='inserted'`, id) != 1 {
		t.Fatal("a rescan removed the inserted recommendation")
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO clicks(site_id, article_id, recommendation_id) SELECT $1, article_id, id FROM recommendations WHERE id=$2`, siteID, id); err != nil {
		t.Fatal(err)
	}
	scan()
	if got := countRows(t, db, `SELECT COUNT(*) FROM recommendations`); got != total {
		t.Fatalf("rescan left %d recommendations, want %d", got, total)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO user_programs(site_id, name, domain) VALUES($1, 'Semrush', 'semrush.com')`, siteID); err != nil {
		t.Fatal(err)
	}
	scan()
	if got := countRows(t, db, `SELECT COUNT(*) FROM recommendations WHERE user_program_id IS NOT NULL`); got != 0 {
		t.Fatal("a rescan recommended the inserted product again as a user program")
	}
}
