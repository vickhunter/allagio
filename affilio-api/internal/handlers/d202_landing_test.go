package handlers

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestD202PublicOffersDistinguishesLandingFetch(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ginMode(t)
	maker := insertPublisherMaker(t, db)
	regularID := insertTrustOffer(t, db, maker, "Regular offer", "verified", "", "")
	testID := insertTrustOffer(t, db, maker, "TEST offer", "verified", "", "")
	entry := &AgentEntry{DB: db}
	r := gin.New()
	r.GET("/v1/offers", entry.PublicOffers)
	r.GET("/v1/offers/:id", entry.PublicOffer)

	landing := map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Dest": "empty"}
	cases := []struct {
		name     string
		headers  map[string]string
		wantTest bool
	}{
		{"api_client", nil, true},
		{"landing_fetch", landing, false},
		{"browser_navigation", map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Dest": "document"}, true},
		{"cross_site_fetch", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Dest": "empty"}, true},
		{"same_site_fetch", map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Dest": "empty"}, true},
	}
	for _, mode := range []struct {
		name string
		test bool
	}{{"live_mode", false}, {"test_mode", true}} {
		t.Run(mode.name, func(t *testing.T) {
			db.TestOffers = mode.test
			baseline, _ := postJSON(t, r, http.MethodGet, "/v1/offers", nil, nil)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					rec, body := postJSON(t, r, http.MethodGet, "/v1/offers", nil, tc.headers)
					if rec.Code != http.StatusOK {
						t.Fatalf("offers: %d %s", rec.Code, rec.Body.String())
					}
					want := map[string]string{regularID: ""}
					vary, cache := "", "public, max-age=60"
					if mode.test {
						vary = "Sec-Fetch-Site, Sec-Fetch-Dest"
						if tc.wantTest {
							want[testID], cache = "TEST", "no-store"
						}
					}
					rows, _ := body["offers"].([]any)
					got := map[string]string{}
					for _, raw := range rows {
						row := raw.(map[string]any)
						id := row["offer_id"].(string)
						badge, _ := row["badge"].(string)
						got[id] = badge
						if id == testID && row["test"] != true {
							t.Fatalf("TEST offer missing marker: %v", row)
						}
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("offer IDs and badges = %v, want %v", got, want)
					}
					if rec.Header().Get("Vary") != vary || rec.Header().Get("Cache-Control") != cache {
						t.Fatalf("unexpected cache headers: %v", rec.Header())
					}
					if !mode.test && (rec.Body.String() != baseline.Body.String() || !reflect.DeepEqual(rec.Header(), baseline.Header())) {
						t.Fatalf("live response changed with fetch metadata: %s %v", rec.Body.String(), rec.Header())
					}
				})
			}
		})
	}

	t.Run("landing_headers_do_not_filter_offer_detail", func(t *testing.T) {
		db.TestOffers = true
		rec, body := postJSON(t, r, http.MethodGet, "/v1/offers/"+testID, nil, landing)
		card, _ := body["offer"].(map[string]any)
		if rec.Code != http.StatusOK || card["offer_id"] != testID || card["badge"] != "TEST" || card["test"] != true ||
			rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Vary") != "" {
			t.Fatalf("TEST offer detail changed: %d %s %v", rec.Code, rec.Body.String(), rec.Header())
		}
	})
}

func TestD202OtherLandingFeedsDoNotExposeTestOffers(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ginMode(t)
	db.TestOffers = true
	maker := insertPublisherMaker(t, db)
	regularID := insertTrustOffer(t, db, maker, "Brevo", "joined", "https://programs.example/regular", "")
	testID := insertTrustOffer(t, db, maker, "TEST Brevo", "joined", "https://programs.example/test", "")
	owner := insertDealOwner(t, db, "test-maker@landing.example", "")
	peer := insertDealOwner(t, db, "peer@landing.example", "")
	insertORPOffer(t, db, "off_d202_landing", owner, `{"title":"TEST standing offer"}`, true)
	insertORPDeal(t, db, "deal_d202_landing", `{"kind":"affiliate","title":"Regular deal"}`,
		owner, "orp:allagio.test/"+owner, peer, "orp:allagio.test/"+peer, "active")

	r := gin.New()
	entry := &AgentEntry{DB: db, BaseURL: "https://allagio.test"}
	r.GET("/v1/stats", entry.PublicStats)
	r.GET("/v1/deals/recent", entry.PublicDeals)
	r.GET("/api/preview/default-offers", (&PreviewHandler{DB: db}).DefaultOffers)
	for _, tc := range []struct {
		path  string
		check func(string) bool
	}{
		{"/v1/stats", func(body string) bool {
			var stats struct{ Offers int }
			return json.Unmarshal([]byte(body), &stats) == nil && stats.Offers == 1
		}},
		{"/v1/deals/recent", func(body string) bool {
			return strings.Contains(body, `"offerer":{"listed":false,"role":"agent"}`) &&
				!strings.Contains(body, "TEST standing offer")
		}},
		{"/api/preview/default-offers", func(body string) bool {
			var feed struct{ Offers []struct{ ID string } }
			return json.Unmarshal([]byte(body), &feed) == nil && len(feed.Offers) == 1 &&
				feed.Offers[0].ID == regularID && !strings.Contains(body, testID)
		}},
	} {
		t.Run(tc.path[1:], func(t *testing.T) {
			rec, _ := postJSON(t, r, http.MethodGet, tc.path, nil, nil)
			if rec.Code != http.StatusOK || !tc.check(rec.Body.String()) {
				t.Fatalf("unexpected landing feed: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
