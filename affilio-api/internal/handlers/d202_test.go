package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"affilio-api/internal/config"
	"github.com/gin-gonic/gin"
)

func TestD202MakerTestOffersUseServerMode(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	maker, err := db.CreateMaker(ctx, "d202-hash", "d202", "d202@example.com", "D202")
	if err != nil {
		t.Fatal(err)
	}
	draft := func(title, readiness string) (product, offer string) {
		t.Helper()
		if err := db.Pool.QueryRow(ctx, `INSERT INTO products (maker_id,name,website_url,product_type,readiness_status)
VALUES ($1,$2,'https://d202.example','saas',$3) RETURNING id`, maker, title, readiness).Scan(&product); err != nil {
			t.Fatal(err)
		}
		if err := db.Pool.QueryRow(ctx, `INSERT INTO offers (product_id,commission_type,commission_value,landing_url,listing_trust)
VALUES ($1,'percentage',20,'https://d202.example','verified') RETURNING id`, product).Scan(&offer); err != nil {
			t.Fatal(err)
		}
		return product, offer
	}
	product, testID := draft("Writing tools [TEST] sponsored placement", "failing")
	_, otherTestID := draft("TEST sponsored placement", "ready")
	_, regularID := draft("Writing tools", "failing")
	_, readyID := draft("Ready writing tools", "ready")
	entry := &AgentEntry{DB: db, ClaimsCheck: config.ClaimsStub}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("maker_id", maker)
		c.Next()
	})
	offers := &OffersHandler{DB: db, ClaimsCheck: config.ClaimsStub}
	r.POST("/v1/maker/offers/:id/submit", offers.Submit)
	r.PATCH("/v1/maker/products/:id", (&ProductsHandler{DB: db}).Patch)
	r.GET("/v1/offers", entry.PublicOffers)
	r.GET("/v1/offers/:id", entry.PublicOffer)
	submit := func(id string, status int) map[string]any {
		t.Helper()
		rec, body := postJSON(t, r, http.MethodPost, "/v1/maker/offers/"+id+"/submit?test_mode=true", gin.H{"test": true, "payment_mode": "test"}, map[string]string{"X-Test-Mode": "true"})
		if rec.Code != status {
			t.Fatalf("submit got %d want %d: %s", rec.Code, status, rec.Body.String())
		}
		return body
	}
	submit(otherTestID, http.StatusConflict)
	submit(regularID, http.StatusConflict)
	db.TestOffers = true
	if result := submit(testID, http.StatusOK); result["test"] != true || result["badge"] != "TEST" || result["program_id"] != nil {
		t.Fatalf("TEST submit missing badge or published to live catalog: %v", result)
	}
	submit(regularID, http.StatusConflict)
	submit(readyID, http.StatusOK)
	rec, body := postJSON(t, r, http.MethodGet, "/v1/offers/"+testID, nil, nil)
	card, _ := body["offer"].(map[string]any)
	if rec.Code != http.StatusOK || card["test"] != true || card["badge"] != "TEST" {
		t.Fatalf("TEST detail: %s", rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodGet, "/v1/offers", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"badge":"TEST"`) || !strings.Contains(rec.Body.String(), readyID) {
		t.Fatalf("TEST and normal offers must both list: %s", rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPatch, "/v1/maker/products/"+product, gin.H{"name": "Unmarked writing tools"}, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("renaming a listed TEST offer returned %d", rec.Code)
	}

	db.TestOffers = false
	rec, _ = postJSON(t, r, http.MethodGet, "/v1/offers?test_mode=true", nil, nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), testID) || !strings.Contains(rec.Body.String(), readyID) {
		t.Fatalf("live feed leaked TEST or lost regular offer: %s", rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodGet, "/v1/offers/"+testID+"?test=true", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("TEST detail outside server test mode returned %d", rec.Code)
	}
}

func TestD202StandingTestOfferHiddenOutsideTestMode(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, ClaimsCheck: config.ClaimsStub}
	hosted := &HostedHandler{DB: db}
	r := mountORP(entry, &ORPHost{Entry: entry})
	r.GET("/v1/directory/makers", hosted.DirectoryMakers)
	makerKey, maker := joinParty(t, r)
	publisherKey, publisher := joinParty(t, r)
	terms := testTerms()
	const title = "TEST writing tools"
	terms["title"] = title
	submit := func(id string) (*http.Response, map[string]any) {
		t.Helper()
		msg := orpEnvelope("offer", id, maker, map[string]any{"terms": terms})
		rec, doc := postJSON(t, r, http.MethodPost, "/orp?test_mode=true", msg, bearerHeader(makerKey))
		return rec.Result(), doc
	}
	if rec, _ := submit("m_d202_denied"); rec.StatusCode != http.StatusForbidden {
		t.Fatalf("standing TEST offer in live mode got %d", rec.StatusCode)
	}
	db.TestOffers = true
	rec, doc := submit("m_d202_standing")
	if rec.StatusCode != http.StatusOK {
		t.Fatalf("standing TEST offer got %d: %v", rec.StatusCode, doc)
	}
	inner := doc["body"].(map[string]any)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE orp_offers SET listed=true WHERE id=$1`, inner["id"]); err != nil {
		t.Fatal(err)
	}
	discover := orpEnvelope("discover", "m_d202_discover", publisher, map[string]any{"want": "offers", "query": title})
	result, _ := postJSON(t, r, http.MethodPost, "/orp", discover, bearerHeader(publisherKey))
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), title) || !strings.Contains(result.Body.String(), `"pool":"test"`) {
		t.Fatalf("ORP discover did not return marked TEST offer: %s", result.Body.String())
	}
	result, _ = postJSON(t, r, http.MethodGet, "/v1/directory/makers", nil, nil)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"badge":"TEST"`) {
		t.Fatalf("maker directory did not show TEST badge: %s", result.Body.String())
	}
	db.TestOffers = false
	result, _ = postJSON(t, r, http.MethodPost, "/orp", discover, bearerHeader(publisherKey))
	if result.Code != http.StatusForbidden || strings.Contains(result.Body.String(), title) {
		t.Fatalf("cached ORP discover leaked TEST: %s", result.Body.String())
	}
	discover["id"] = "m_d202_live_discover"
	result, _ = postJSON(t, r, http.MethodPost, "/orp", discover, bearerHeader(publisherKey))
	if result.Code != http.StatusOK || strings.Contains(result.Body.String(), title) {
		t.Fatalf("fresh live ORP discover leaked TEST: %s", result.Body.String())
	}
	result, _ = postJSON(t, r, http.MethodGet, "/v1/directory/makers?test_mode=true", nil, nil)
	if result.Code != http.StatusOK || strings.Contains(result.Body.String(), title) {
		t.Fatalf("live maker directory leaked TEST: %s", result.Body.String())
	}
}
