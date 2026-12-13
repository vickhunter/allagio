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
	submit := func(t *testing.T, id string, status int, query string, payload any, headers map[string]string) map[string]any {
		t.Helper()
		rec, body := postJSON(t, r, http.MethodPost, "/v1/maker/offers/"+id+"/submit"+query, payload, headers)
		if rec.Code != status {
			t.Fatalf("submit got %d want %d: %s", rec.Code, status, rec.Body.String())
		}
		return body
	}
	t.Run("rejects_test_offer_outside_test_mode_even_when_ready", func(t *testing.T) {
		submit(t, otherTestID, http.StatusConflict, "", nil, nil)
	})
	for _, tc := range []struct {
		name, query string
		payload     any
		headers     map[string]string
	}{
		{name: "query_cannot_enable_test_mode", query: "?test_mode=true"},
		{name: "header_cannot_enable_test_mode", headers: map[string]string{"X-Test-Mode": "true"}},
		{name: "body_cannot_enable_test_mode", payload: gin.H{"test": true, "payment_mode": "test"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			submit(t, otherTestID, http.StatusConflict, tc.query, tc.payload, tc.headers)
		})
	}
	t.Run("non_test_failing_offer_rejected_in_live_mode", func(t *testing.T) {
		submit(t, regularID, http.StatusConflict, "", nil, nil)
	})
	db.TestOffers = true
	t.Run("test_offer_bypasses_readiness_and_lists_with_badge", func(t *testing.T) {
		if result := submit(t, testID, http.StatusOK, "", nil, nil); result["test"] != true || result["badge"] != "TEST" || result["program_id"] != nil {
			t.Fatalf("TEST submit missing badge or published to live catalog: %v", result)
		}
		if count, err := db.CountListedOffers(ctx, maker); err != nil || count != 0 {
			t.Fatalf("TEST offer consumed live catalog capacity: count %d, err %v", count, err)
		}
		rec, body := postJSON(t, r, http.MethodGet, "/v1/offers/"+testID, nil, nil)
		card, _ := body["offer"].(map[string]any)
		if rec.Code != http.StatusOK || card["test"] != true || card["badge"] != "TEST" {
			t.Fatalf("TEST detail: %s", rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("TEST detail must not be cached: %q", got)
		}
		rec, _ = postJSON(t, r, http.MethodGet, "/v1/offers", nil, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"badge":"TEST"`) || !strings.Contains(rec.Body.String(), testID) {
			t.Fatalf("TEST offer must list with badge: %s", rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("feed with TEST offers must not be cached: %q", got)
		}
		rec, _ = postJSON(t, r, http.MethodPatch, "/v1/maker/products/"+product, gin.H{"name": "Unmarked writing tools"}, nil)
		if rec.Code != http.StatusConflict {
			t.Fatalf("renaming a listed TEST offer returned %d", rec.Code)
		}
	})
	t.Run("non_test_offer_still_requires_readiness_in_test_mode", func(t *testing.T) {
		submit(t, regularID, http.StatusConflict, "", nil, nil)
		submit(t, readyID, http.StatusOK, "", nil, nil)
		rec, _ := postJSON(t, r, http.MethodGet, "/v1/offers/"+readyID, nil, nil)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"badge":"TEST"`) {
			t.Fatalf("regular offer should list without TEST badge: %s", rec.Body.String())
		}
		if count, err := db.CountListedOffers(ctx, maker); err != nil || count != 1 {
			t.Fatalf("regular offer should use live catalog capacity: count %d, err %v", count, err)
		}
	})
	t.Run("test_offer_hidden_from_live_feed_and_detail", func(t *testing.T) {
		_, hiddenID := draft("TEST hidden offer", "failing")
		_, liveID := draft("Live regular offer", "ready")
		submit(t, hiddenID, http.StatusOK, "", nil, nil)
		db.TestOffers = false
		submit(t, liveID, http.StatusOK, "", nil, nil)
		rec, _ := postJSON(t, r, http.MethodGet, "/v1/offers?test_mode=true", nil, nil)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), hiddenID) || !strings.Contains(rec.Body.String(), liveID) {
			t.Fatalf("live feed leaked TEST or lost regular offer: %s", rec.Body.String())
		}
		rec, _ = postJSON(t, r, http.MethodGet, "/v1/offers/"+hiddenID+"?test=true", nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("TEST detail outside server test mode returned %d", rec.Code)
		}
	})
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
