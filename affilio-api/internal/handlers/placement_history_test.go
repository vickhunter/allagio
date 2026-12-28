package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlacementHistoryKeepsCreditWhenSeatIsReplaced(t *testing.T) {
	entry, r := proofHost(t, nil)
	ctx := context.Background()
	_, maker := joinParty(t, r)
	_, publisher := joinParty(t, r)
	_, replacement := joinParty(t, r)
	now := time.Now().UTC().Truncate(time.Second)
	terms := `{"title":"A placement","obligations":[{"id":"place","action":"place","by":"publisher"}]}`
	obligations := fmt.Sprintf(`[{"id":"place","state":"verified","verified_at":%q,"verified_by":%q}]`, now.Format(time.RFC3339), publisher)
	seats := func(party string) string {
		return fmt.Sprintf(`{"seats":[{"id":%q,"role":"offerer"},{"id":%q,"role":"publisher"}]}`, maker, party)
	}
	if _, err := entry.DB.Pool.Exec(ctx, `
INSERT INTO orp_deals(id,offerer_owner,acceptor_owner,offerer_party,acceptor_party,terms,terms_hash,state,obligations,parties,created_at,updated_at)
VALUES('replacement-deal',$1,$2,$3,$4,$5,'hash','active',$6,$7,$8,$8)`,
		ownerOfParty(maker), ownerOfParty(replacement), maker, replacement, terms, obligations, seats(publisher), now); err != nil {
		t.Fatal(err)
	}
	assertCredit := func() {
		t.Helper()
		histories, err := entry.DB.PublicPlacementHistory(ctx, nil, []string{publisher, replacement}, now)
		if err != nil {
			t.Fatal(err)
		}
		if history := histories[publisher]; history == nil || history.VerifiedPlacements90d != 1 || histories[replacement] != nil {
			t.Fatalf("credit must stay with the original publisher: %+v", histories)
		}
	}
	assertCredit()
	if _, err := entry.DB.Pool.Exec(ctx, `UPDATE orp_deals SET parties=$1 WHERE id='replacement-deal'`, seats(replacement)); err != nil {
		t.Fatal(err)
	}
	assertCredit()
}

func TestPublicPlacementHistory(t *testing.T) {
	entry, r := proofHost(t, nil)
	ctx := context.Background()
	db := entry.DB
	_, maker := joinParty(t, r)
	_, publisher := joinParty(t, r)
	_, private := joinParty(t, r)
	now := time.Now().UTC().Truncate(time.Second)
	recent := now.Add(-48 * time.Hour)
	stamp := recent.Format(time.RFC3339)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE owners SET human_login=true WHERE id IN ($1,$2,$3)`, ownerOfParty(maker), ownerOfParty(publisher), ownerOfParty(private))
	exec(`
INSERT INTO orp_offers (id,owner_id,party,terms,terms_hash,created_at,listed)
VALUES ('standing-public',$1,$2,'{"title":"Public Publisher"}','hash',$5,true),
       ('standing-private',$3,$4,'{"title":"Private Draft"}','hash',$5,false),
       ('standing-expired',$3,$4,'{"title":"Expired Listing","expires_at":"2020-01-01T00:00:00Z"}','hash',$5,true),
       ('standing-new-expired',$1,$2,'{"title":"Old Listing","expires_at":"2020-01-01T00:00:00Z"}','hash',$6,true)`,
		ownerOfParty(publisher), publisher, ownerOfParty(private), private, recent, now)
	makerID, _ := createTestMaker(t, db)
	var productID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,website_url,product_type)
VALUES($1,'History Product','https://merchant.example','saas') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	addOffer := func(status string) string {
		t.Helper()
		var id string
		if err := db.Pool.QueryRow(ctx, `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust)
VALUES($1,$2,'percentage',30,'https://merchant.example','verified') RETURNING id`, productID, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	offerID, reportOnly, draft := addOffer("listed"), addOffer("listed"), addOffer("draft")
	siteID := createTestSite(t, db, "history-test-key", "history-test.example", "History site")
	for _, id := range []string{offerID, reportOnly} {
		exec(`INSERT INTO placement_proposals(site_id,offer_id,surface_url,context,copy,disclosure,reason,terms_snapshot,status,receipt,expires_at)
VALUES($1,$2,'https://private.example/self-report','','','','','{}','committed','{"publication_status":"publisher_reported"}',$3)`, siteID, id, now)
	}
	terms := `{"title":"A placement","kind":"affiliate","obligations":[{"id":"place","action":"place","by":"acceptor"}]}`
	verified := fmt.Sprintf(`{"id":"place","state":"verified","method":"proof_url","verified_at":%q,"url":"https://private.example/proof"}`, stamp)
	addDeal := func(id, offer, acceptor, dealTerms, proofs string, updated time.Time) {
		t.Helper()
		exec(`INSERT INTO orp_deals(id,offer_id,offerer_owner,acceptor_owner,offerer_party,acceptor_party,terms,terms_hash,state,obligations,created_at,updated_at)
VALUES($1,NULLIF($2,''),$3,$4,$5,$6,$7,'hash','completed',$8,$9,$9)`,
			id, offer, ownerOfParty(maker), ownerOfParty(acceptor), maker, acceptor, dealTerms, proofs, updated)
	}
	addDeal("live-deal", offerID, publisher, terms, "["+verified+","+verified+"]", now)
	addDeal("test-deal", offerID, publisher, strings.Replace(terms, `"A placement"`, `"TEST placement"`, 1), "["+verified+"]", now)
	addDeal("test-flag-deal", offerID, publisher, strings.Replace(terms, "{", `{"test":true,`, 1), "["+verified+"]", now)
	addDeal("fixture-deal", offerID, publisher, terms, `[{"id":"place","state":"verified","test_fixture":true}]`, now)
	addDeal("attested-deal", offerID, publisher, terms, `[{"id":"place","state":"verified","method":"attestation"}]`, now)
	addDeal("old-deal", offerID, publisher, terms, `[{"id":"place","state":"verified","verified_at":"2020-01-01T00:00:00Z"}]`, now)
	addDeal("bad-time-deal", offerID, publisher, terms, `[{"id":"place","state":"verified","verified_at":"not a timestamp"}]`, now)
	addDeal("old-fallback", offerID, publisher, terms, `[{"id":"place","state":"verified"}]`, now.Add(-91*24*time.Hour))
	for _, action := range []string{"comment", "repost"} {
		socialTerms := strings.Replace(terms, `"action":"place"`, `"action":"`+action+`"`, 1)
		addDeal("verified-"+action, offerID, publisher, socialTerms, "["+verified+"]", now)
	}
	addDeal("private-deal", draft, private, terms, "["+verified+"]", now)

	hosted := &HostedHandler{DB: db, AssetsPath: filepath.Join("..", "..", "..", "affilio-wp", "admin", "build")}
	r.GET("/marketplace/:id", hosted.MarketplaceOffer)
	offerSchema := compileOfferSchema(t, offerSchemaV1)
	assertHistory := func(item map[string]any, want string) {
		t.Helper()
		value, exists := item["placement_history"]
		if want == "" {
			if exists {
				t.Fatalf("unexpected placement_history: %v", item)
			}
			return
		}
		history, _ := value.(map[string]any)
		if len(history) != 3 || history["verified_placements_90d"] != float64(1) || history["last_verified_at"] != want || history["window_days"] != float64(90) {
			t.Fatalf("placement_history: %v; want one verification at %s", history, want)
		}
	}
	get := func(path string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != code {
			t.Fatalf("%s: got %d, want %d: %s", path, w.Code, code, w.Body.String())
		}
		return w.Body.String()
	}
	check := func(want string) {
		t.Helper()
		var deals struct {
			Deals []struct{ Offerer, Acceptor map[string]any }
		}
		raw := get("/v1/deals/recent", 200)
		if err := json.Unmarshal([]byte(raw), &deals); err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{maker, publisher, private, ownerOfParty(publisher), "private.example", "Private Draft", "Expired Listing", "live-deal", "counterparty"} {
			if strings.Contains(raw, secret) {
				t.Fatalf("private data %q leaked: %s", secret, raw)
			}
		}
		var named, anonymous int
		for _, deal := range deals.Deals {
			assertHistory(deal.Offerer, "")
			if deal.Acceptor["listed"] == true {
				named++
				if deal.Acceptor["name"] != "Public Publisher" {
					t.Fatalf("wrong listed face: %v", deal.Acceptor)
				}
				assertHistory(deal.Acceptor, want)
			} else {
				anonymous++
				assertHistory(deal.Acceptor, "")
			}
		}
		if named == 0 || anonymous == 0 {
			t.Fatalf("expected listed and private parties: %s", raw)
		}
		var feed struct{ Offers []map[string]any }
		if err := json.Unmarshal([]byte(get("/v1/offers", 200)), &feed); err != nil {
			t.Fatal(err)
		}
		if len(feed.Offers) != 2 {
			t.Fatalf("public offers: %v", feed.Offers)
		}
		var cards struct {
			Surfaces []struct {
				Model struct {
					OfferID string `json:"offer_id"`
					Count   int    `json:"verified_placements_90d"`
				} `json:"data_model"`
			} `json:"a2ui_surfaces"`
		}
		if err := json.Unmarshal([]byte(get("/v1/offers?include_a2ui=1", 200)), &cards); err != nil || len(cards.Surfaces) != 2 {
			t.Fatalf("expected two offer surfaces: %v", err)
		}
		for _, card := range cards.Surfaces {
			expected := 0
			if card.Model.OfferID == offerID && want != "" {
				expected = 1
			}
			if card.Model.Count != expected {
				t.Fatalf("wrong verified count: %+v", card.Model)
			}
		}
		for _, offer := range feed.Offers {
			if err := offerSchema.Validate(offer); err != nil {
				t.Fatal(err)
			}
			if offer["offer_id"] == offerID {
				assertHistory(offer, want)
			} else {
				assertHistory(offer, "")
			}
		}
		var detail struct{ Offer map[string]any }
		if err := json.Unmarshal([]byte(get("/v1/offers/"+offerID, 200)), &detail); err != nil {
			t.Fatal(err)
		}
		assertHistory(detail.Offer, want)
		html := get("/marketplace/"+offerID, 200)
		if strings.Contains(html, "1 verified placement in the last 90 days") != (want != "") || strings.Contains(html, "private.example") {
			t.Fatalf("unwanted SSR proof content or missing count (want %q)", want)
		}
	}
	check(stamp)
	get("/v1/offers/"+draft, 404)
	get("/marketplace/"+draft, 404)
	exec(`UPDATE orp_deals SET obligations='[{"id":"place","state":"failed","method":"proof_url"}]' WHERE id='live-deal'`)
	check("")
	addDeal("legacy-verified", offerID, publisher, terms, `[{"id":"place","state":"verified","method":"link"}]`, now)
	check("")
}
