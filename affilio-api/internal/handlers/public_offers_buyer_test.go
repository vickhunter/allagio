package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestPublicOfferBuyerFields(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, key := createTestMaker(t, db)
	maker := newMakerRouter(db)
	public := publicOfferRouter(db)

	cases := []struct {
		name, kind, currency, audience, status string
		amount                                 any
	}{
		{"fixed", "fixed", "usd", "Solo Creators", "listed", 500},
		{"from", "from", "USD", "Solo Creators", "listed", 400},
		{"free", "free", "", "Solo Creators", "listed", nil},
		{"quote", "quote", "", "Solo Creators", "listed", nil},
		{"unknown", "", "", "Solo Creators", "listed", nil},
		{"foreign", "fixed", "EUR", "Solo Creators", "listed", 300},
		{"high", "from", "USD", "Solo Creators", "listed", 501},
		{"team", "fixed", "USD", "Teams", "listed", 200},
		{"draft", "fixed", "USD", "Solo Creators", "draft", 1},
	}
	offerIDs := make(map[string]string)
	details := make(map[string]any)
	for _, tc := range cases {
		payload := map[string]any{
			"name": tc.name, "tagline": "Not a buyer summary", "website_url": "https://product.example",
			"pricing_url": "https://product.example/pricing", "audience_tags": []string{" " + tc.audience + " ", strings.ToLower(tc.audience), ""},
		}
		if tc.kind != "" {
			payload["pricing"] = map[string]any{"kind": tc.kind, "currency": tc.currency, "amount_minor": tc.amount}
		}
		if tc.name == "fixed" {
			payload["buyer_summary"] = "  Initial buyer summary. "
			payload["buyer_terms_url"] = " https://product.example/initial "
		}
		rec, created := doJSON(t, maker, http.MethodPost, "/v1/maker/products", key, payload)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", tc.name, rec.Code, rec.Body)
		}
		id := created["id"].(string)
		if got := created["audience_tags"]; !reflect.DeepEqual(got, []any{strings.ToLower(tc.audience)}) {
			t.Fatalf("normalized audience tags: %#v", got)
		}
		if tc.name == "fixed" {
			if created["buyer_summary"] != "Initial buyer summary." || created["buyer_terms_url"] != "https://product.example/initial" {
				t.Fatalf("create buyer fields: %s", rec.Body)
			}
			path := "/v1/maker/products/" + id
			rec, updated := doJSON(t, maker, http.MethodPatch, path, key, map[string]any{
				"buyer_summary":   "  Creative tools for solo work. ",
				"buyer_terms_url": " https://product.example/buyers ",
				"pricing": map[string]any{
					"kind": "fixed", "amount_minor": 500, "currency": "usd", "billing_period": " month ",
					"source_url": "https://product.example/source", "checked_at": "2025-07-01T10:00:00+02:00",
				},
			})
			if rec.Code != http.StatusOK || updated["buyer_summary"] != "Creative tools for solo work." ||
				updated["buyer_terms_url"] != "https://product.example/buyers" ||
				updated["pricing"].(map[string]any)["currency"] != "USD" {
				t.Fatalf("patch buyer product: %d %s", rec.Code, rec.Body)
			}
			rec, read := doJSON(t, maker, http.MethodGet, path, key, nil)
			if rec.Code != http.StatusOK || !reflect.DeepEqual(read, updated) {
				t.Fatalf("read updated product: %d %s", rec.Code, rec.Body)
			}
		}
		var offerID string
		err := db.Pool.QueryRow(context.Background(), `
INSERT INTO offers(product_id, status, commission_type, commission_value, commission_currency, landing_url, terms, listing_trust)
VALUES ($1,$2,'percentage',20,'EUR','https://product.example','Publisher terms','verified') RETURNING id`, id, tc.status).Scan(&offerID)
		if err != nil {
			t.Fatal(err)
		}
		offerIDs[tc.name] = offerID
		rec, detail := doJSON(t, public, http.MethodGet, "/v1/offers/"+offerID, "", nil)
		if tc.status == "draft" {
			if rec.Code != http.StatusNotFound {
				t.Fatalf("draft offer details exposed: %d %s", rec.Code, rec.Body)
			}
			continue
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("detail %s: %d %s", tc.name, rec.Code, rec.Body)
		}
		offer := detail["offer"].(map[string]any)
		details[offerID] = offer
		product := offer["product"].(map[string]any)
		price := product["pricing"].(map[string]any)
		kind := tc.kind
		if kind == "" {
			kind = "unknown"
		}
		var amount any
		if tc.amount != nil {
			amount = float64(tc.amount.(int))
		}
		if offer["terms"] != "Publisher terms" || offer["commission_value"] != float64(20) ||
			offer["commission_currency"] != "EUR" || product["product_url"] != "https://product.example" ||
			price["kind"] != kind || price["amount_minor"] != amount {
			t.Fatalf("product / publisher fields for %s: %#v", tc.name, offer)
		}
		if tc.name == "fixed" {
			if product["summary"] != "Creative tools for solo work." || product["buyer_terms_url"] != "https://product.example/buyers" ||
				price["source_url"] != "https://product.example/source" || price["checked_at"] != "2025-07-01T08:00:00Z" ||
				price["billing_period"] != "month" || price["currency"] != "USD" {
				t.Fatalf("maker-entered fields: %#v", product)
			}
		} else if product["summary"] != "" || product["buyer_terms_url"] != nil ||
			price["source_url"] != "https://product.example/pricing" || price["checked_at"] != nil {
			t.Fatalf("missing fields and pricing source fallback: %#v", product)
		}
	}

	verifyOffers := func(body map[string]any, names ...string) {
		t.Helper()
		want := make([]string, 0, len(names))
		for _, name := range names {
			want = append(want, offerIDs[name])
		}
		got := make([]string, 0)
		for _, item := range body["offers"].([]any) {
			id := item.(map[string]any)["offer_id"].(string)
			got = append(got, id)
			if !reflect.DeepEqual(item, details[id]) {
				t.Fatalf("list and detail differ: %#v / %#v", item, details[id])
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("got offer IDs %v; want %v (%v)", got, want, names)
		}
	}
	for _, tc := range []struct {
		query string
		names []string
	}{
		{"", []string{"fixed", "from", "free", "quote", "unknown", "foreign", "high", "team"}},
		{"?audience=SOLO+CREATORS", []string{"fixed", "from", "free", "quote", "unknown", "foreign", "high"}},
		{"?audience=solo", nil},
		{"?price_max_minor=500&currency=usd", []string{"fixed", "from", "free", "team"}},
		{"?price_max_minor=500&currency=USD&audience=solo+creators", []string{"fixed", "from", "free"}},
		{"?price_max_minor=0&currency=EUR", []string{"free"}},
	} {
		rec, body := doJSON(t, public, http.MethodGet, "/v1/offers"+tc.query, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("query %q: %d %s", tc.query, rec.Code, rec.Body)
		}
		verifyOffers(body, tc.names...)
	}

	const filters = "price_max_minor=500&currency=USD&audience=solo+creators"
	rec, first := doJSON(t, public, http.MethodGet, "/v1/offers?limit=1&"+filters, "", nil)
	cursor, _ := first["next_cursor"].(string)
	if rec.Code != http.StatusOK || cursor == "" {
		t.Fatalf("missing cursor: %d %s", rec.Code, rec.Body)
	}
	for _, query := range []string{
		"price_max_minor=500&currency=USD&audience=teams",
		"price_max_minor=501&currency=USD&audience=solo+creators",
		"price_max_minor=500&currency=EUR&audience=solo+creators",
		"audience=solo+creators",
	} {
		rec, body := doJSON(t, public, http.MethodGet, "/v1/offers?"+query+"&cursor="+url.QueryEscape(cursor), "", nil)
		if rec.Code != http.StatusBadRequest || body["code"] != "cursor_filter" {
			t.Fatalf("cursor reused with %s: %d %s", query, rec.Code, rec.Body)
		}
	}
	if ids := walkOfferPages(t, public, "limit=1&"+filters, "", 3); len(ids) != 3 {
		t.Fatalf("buyer-filtered pagination returned %v", ids)
	}

	server := httptest.NewServer(public)
	defer server.Close()
	mcp := publicOfferRouter(db)
	mcp.POST("/v1/mcp", (&MCPHandler{LoopbackURL: server.URL}).Receive)
	rec, body := postJSON(t, mcp, http.MethodPost, "/v1/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "browse_offers", "arguments": map[string]any{
			"audience": "SOLO CREATORS", "price_max_minor": 500, "currency": "USD",
		}},
	}, nil)
	result, _ := body["result"].(map[string]any)
	if rec.Code != http.StatusOK || result["isError"] != false {
		t.Fatalf("browse_offers: %d %s", rec.Code, rec.Body)
	}
	content := result["content"].([]any)[0].(map[string]any)["text"].(string)
	var offers map[string]any
	if err := json.Unmarshal([]byte(content), &offers); err != nil {
		t.Fatal(err)
	}
	verifyOffers(offers, "fixed", "from", "free")
}

func TestPublicOfferBuyerFilterErrors(t *testing.T) {
	r := publicOfferRouter(nil)
	for _, tc := range []struct{ query, code string }{
		{"price_max_minor=500", "pricing_filter_invalid"},
		{"currency=USD", "pricing_filter_invalid"},
		{"price_max_minor=-1&currency=USD", "price_max_invalid"},
		{"price_max_minor=1.5&currency=USD", "price_max_invalid"},
		{"price_max_minor=9223372036854775808&currency=USD", "price_max_invalid"},
		{"price_max_minor=&currency=USD", "price_max_invalid"},
		{"price_max_minor=10&currency=US1", "currency_invalid"},
		{"price_max_minor=10&currency=EU", "currency_invalid"},
		{"price_max_minor=10&currency=", "currency_invalid"},
	} {
		rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?"+tc.query, "", nil)
		if rec.Code != http.StatusBadRequest || body["code"] != tc.code {
			t.Errorf("%s: %d %s, want 400 %s", tc.query, rec.Code, rec.Body, tc.code)
		}
	}
}

func TestMakerBuyerPricingValidation(t *testing.T) {
	r := publicOfferRouter(nil)
	r.POST("/products", (&ProductsHandler{}).Create)
	for _, tc := range []map[string]any{
		{"pricing": map[string]any{"kind": "estimate"}},
		{"pricing": map[string]any{"kind": "fixed", "amount_minor": -1, "currency": "USD"}},
		{"pricing": map[string]any{"kind": "fixed", "amount_minor": 1}},
		{"pricing": map[string]any{"kind": "from", "currency": "USD"}},
		{"pricing": map[string]any{"kind": "quote", "amount_minor": 0}},
		{"pricing": map[string]any{"amount_minor": 0}},
		{"pricing": map[string]any{"kind": "free", "amount_minor": 10}},
		{"pricing": map[string]any{"kind": "free", "currency": "UÜD"}},
		{"pricing": map[string]any{"kind": "free", "source_url": "ftp://products.example"}},
		{"pricing": map[string]any{"kind": "free", "checked_at": "2025-07-01"}},
		{"buyer_terms_url": "javascript:alert(1)"},
		{"buyer_summary": strings.Repeat("é", 1001)},
	} {
		tc["name"], tc["website_url"] = "Example", "https://product.example"
		rec, _ := doJSON(t, r, http.MethodPost, "/products", "", tc)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("create with %v: %d %s", tc, rec.Code, rec.Body)
		}
	}
}
