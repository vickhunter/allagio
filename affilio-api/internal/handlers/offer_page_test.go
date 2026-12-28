package handlers

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/dcp"

	"github.com/gin-gonic/gin"
)

func TestPublicOfferPagesAreComplete(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	makerID, _ := createTestMaker(t, db)
	var productID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,website_url,product_type,primary_category)
VALUES($1,'Paging Catalog','https://paging.example','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 237; i++ {
		trust := "unverified"
		day := fmt.Sprintf("2024-01-%02d", (i%27)+1)
		source := fmt.Sprintf("https://paging.example/src/%d", i)
		var checked *time.Time
		switch {
		case i < 21:
			trust = "verified"
			if i%2 == 0 {
				day = ""
				source = ""
			}
		case i < 41:
			trust = "joined"
		case i >= 230:
			source = ""
		}
		if day != "" {
			at, err := time.Parse("2006-01-02", day)
			if err != nil {
				t.Fatal(err)
			}
			checked = &at
		}
		if _, err := db.Pool.Exec(ctx, `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust,last_checked,source_url)
VALUES($1,'listed','percentage',10,'https://paging.example',$2,$3,$4)`, productID, trust, checked, source); err != nil {
			t.Fatal(err)
		}
	}
	r := publicOfferRouter(db)
	all50 := walkOfferPages(t, r, "limit=50", "", 237)
	all100 := walkOfferPages(t, r, "limit=100", "", 237)
	if strings.Join(all50, ",") != strings.Join(all100, ",") {
		t.Fatal("page size changed which rows came back or their order")
	}
	unfiltered := walkOfferPages(t, r, "", "", 237)
	if strings.Join(unfiltered, ",") != strings.Join(all50, ",") {
		t.Fatal("the default page size is not 50")
	}
	if got := walkOfferPages(t, r, "limit=50&trust=unverified", "unverified", 196); len(got) != 196 {
		t.Fatalf("unverified walk %d", len(got))
	}
	if got := walkOfferPages(t, r, "limit=10&trust=verified", "verified", 21); len(got) != 21 {
		t.Fatalf("verified walk %d", len(got))
	}
	if got := walkOfferPages(t, r, "limit=50&q=Paging", "", 237); strings.Join(got, ",") != strings.Join(all50, ",") {
		t.Fatal("q=Paging dropped or reordered rows")
	}
	srv := httptest.NewServer(r)
	defer srv.Close()
	client := dcp.NewClient(srv.URL, "")
	mcpIDs := walkOfferTool(t, client, map[string]interface{}{"limit": float64(50)}, "")
	if strings.Join(mcpIDs, ",") != strings.Join(all50, ",") {
		t.Fatal("browse_offers pages did not match GET /v1/offers")
	}
	mcpTrust := walkOfferTool(t, client, map[string]interface{}{"limit": float64(50), "trust": "unverified"}, "unverified")
	if len(mcpTrust) != 196 {
		t.Fatalf("browse_offers trust walk %d", len(mcpTrust))
	}
}

func TestPublicOfferCursorRejectsBadInput(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	makerID, _ := createTestMaker(t, db)
	var productID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,website_url,product_type,primary_category)
VALUES($1,'Paging Catalog','https://paging.example','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust,last_checked,source_url)
VALUES($1,'listed','percentage',10,'https://paging.example','verified','2024-06-01','https://paging.example/src')`, productID); err != nil {
			t.Fatal(err)
		}
	}
	r := publicOfferRouter(db)
	rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?limit=1", "", nil)
	if rec.Code != 200 {
		t.Fatalf("first page %d %s", rec.Code, rec.Body.String())
	}
	cursor, _ := body["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("first page did not return a cursor")
	}
	firstID := body["offers"].([]interface{})[0].(map[string]interface{})["offer_id"].(string)
	assertOffer400(t, r, "/v1/offers?trust=joined&cursor="+url.QueryEscape(cursor), "cursor_filter")
	assertOffer400(t, r, "/v1/offers?q=Catalog&cursor="+url.QueryEscape(cursor), "cursor_filter")
	assertOffer400(t, r, "/v1/offers?cursor="+url.QueryEscape("%%%"), "cursor_invalid")
	assertOffer400(t, r, "/v1/offers?cursor="+url.QueryEscape(base64.RawURLEncoding.EncodeToString([]byte(`{}`))), "cursor_invalid")
	assertOffer400(t, r, "/v1/offers?cursor="+url.QueryEscape(base64.RawURLEncoding.EncodeToString([]byte(`{"v":1,"trust":"","q":"","rank":9,"date":"","id":"11111111-1111-1111-1111-111111111111"}`))), "cursor_invalid")
	assertOffer400(t, r, "/v1/offers?cursor="+url.QueryEscape(base64.RawURLEncoding.EncodeToString([]byte(`{"v":1,"trust":"","q":"","category":"","rank":2,"date":"2026-12-11","id":"11111111-1111-1111-1111-111111111111"}`))), "cursor_invalid")
	assertOffer400(t, r, "/v1/offers?limit=101", "limit_invalid")
	assertOffer400(t, r, "/v1/offers?limit=abc", "limit_invalid")
	unknown, unknownBody := doJSON(t, r, http.MethodGet, "/v1/offers?trust=nope", "", nil)
	if unknown.Code != 400 || unknownBody["code"] != "trust_unknown" {
		t.Fatalf("trust_unknown %d %v", unknown.Code, unknownBody)
	}
	bad, badBody := doJSON(t, r, http.MethodGet, "/v1/offers?cursor="+url.QueryEscape("%%%"), "", nil)
	if len(badBody) != len(unknownBody) || badBody["code"] == nil || badBody["error"] == nil || bad.Code != 400 {
		t.Fatalf("malformed shape %v", badBody)
	}
	again, againBody := doJSON(t, r, http.MethodGet, "/v1/offers?limit=2&cursor="+url.QueryEscape(cursor), "", nil)
	if again.Code != 200 {
		t.Fatalf("resume %d %s", again.Code, again.Body.String())
	}
	for _, raw := range againBody["offers"].([]interface{}) {
		if raw.(map[string]interface{})["offer_id"] == firstID {
			t.Fatal("the next page repeated the cursor row")
		}
	}
}

func walkOfferPages(t *testing.T, r *gin.Engine, query, trust string, want int) []string {
	t.Helper()
	var ids []string
	seen := map[string]bool{}
	var prev offerPageKey
	var havePrev bool
	var tied bool
	cursor := ""
	for page := 1; page <= 20; page++ {
		path := "/v1/offers"
		if query != "" || cursor != "" {
			path += "?"
		}
		if query != "" {
			path += query
		}
		if cursor != "" {
			if query != "" {
				path += "&"
			}
			path += "cursor=" + url.QueryEscape(cursor)
		}
		rec, body := doJSON(t, r, http.MethodGet, path, "", nil)
		if rec.Code != 200 {
			t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body.String())
		}
		if _, ok := body["next_cursor"]; !ok {
			t.Fatal("next_cursor missing")
		}
		offers, _ := body["offers"].([]interface{})
		if page == 1 && query == "" && len(offers) != 50 {
			t.Fatalf("default page %d", len(offers))
		}
		for _, raw := range offers {
			item := raw.(map[string]interface{})
			id, _ := item["offer_id"].(string)
			if id == "" || seen[id] {
				t.Fatalf("duplicate or empty id %q", id)
			}
			seen[id] = true
			ids = append(ids, id)
			category, _ := item["category"].(string)
			text, _ := item["commission_text"].(string)
			sourceURL, _ := item["source_url"].(string)
			terms := 0
			if strings.EqualFold(strings.TrimSpace(text), "terms on application") {
				terms = 1
			}
			key := offerPageKey{
				rank:     database.MarketplaceOffer{ListingTrust: item["listing_trust"].(string), SourceURL: sourceURL}.ShelfRank(),
				category: category,
				terms:    terms,
				date:     item["last_checked"].(string),
				id:       id,
				trust:    item["listing_trust"].(string),
			}
			if trust != "" && key.trust != trust {
				t.Fatalf("row trust %s", key.trust)
			}
			if havePrev && !key.after(prev) {
				t.Fatalf("order broke at %s", id)
			}
			if havePrev && key.rank == prev.rank && key.date == prev.date {
				tied = true
			}
			prev = key
			havePrev = true
		}
		next := body["next_cursor"]
		if next == nil {
			if len(ids) != want {
				t.Fatalf("walk %s got %d, want %d", query, len(ids), want)
			}
			if trust == "" && query == "" && !tied {
				t.Fatal("id tiebreak was not exercised")
			}
			return ids
		}
		cursor, _ = next.(string)
		if cursor == "" {
			t.Fatal("next_cursor was empty")
		}
	}
	t.Fatal("paging did not end")
	return nil
}

type offerPageKey struct {
	rank     int
	category string
	terms    int
	date     string
	id       string
	trust    string
}

func (a offerPageKey) after(b offerPageKey) bool {
	if a.rank != b.rank {
		return a.rank > b.rank
	}
	if a.category != b.category {
		return a.category > b.category
	}
	if a.terms != b.terms {
		return a.terms > b.terms
	}
	if a.date != b.date {
		if a.date == "" {
			return true
		}
		if b.date == "" {
			return false
		}
		return a.date < b.date
	}
	return a.id > b.id
}

func walkOfferTool(t *testing.T, client *dcp.Client, args map[string]interface{}, trust string) []string {
	t.Helper()
	var ids []string
	seen := map[string]bool{}
	for page := 1; page <= 20; page++ {
		body, err := dcp.CallTool(client, "browse_offers", args)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := body["next_cursor"]; !ok {
			t.Fatal("mcp next_cursor missing")
		}
		offers, _ := body["offers"].([]interface{})
		for _, raw := range offers {
			item := raw.(map[string]interface{})
			id := item["offer_id"].(string)
			if seen[id] {
				t.Fatalf("mcp duplicate %s", id)
			}
			seen[id] = true
			if trust != "" && item["listing_trust"] != trust {
				t.Fatalf("mcp trust %v", item["listing_trust"])
			}
			ids = append(ids, id)
		}
		next := body["next_cursor"]
		if next == nil {
			return ids
		}
		cursor, _ := next.(string)
		if cursor == "" {
			t.Fatal("mcp next_cursor empty")
		}
		args["cursor"] = cursor
	}
	t.Fatal("mcp paging did not end")
	return nil
}

func assertOffer400(t *testing.T, r *gin.Engine, path, code string) {
	t.Helper()
	rec, body := doJSON(t, r, http.MethodGet, path, "", nil)
	errText, _ := body["error"].(string)
	if rec.Code != 400 || body["code"] != code || errText == "" || len(body) != 2 {
		t.Fatalf("%s: %d %v", code, rec.Code, body)
	}
}
