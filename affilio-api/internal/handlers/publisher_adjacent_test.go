package handlers

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/entry"
)

func TestAdjacentOpportunitiesAreOptInAndReviewOnly(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	_, _, key := signupPublisher(t, r, "adjacent@example.com", "adjacent.example")
	maker := insertPublisherMaker(t, db)
	add := func(provider, name string, keywords []string) string {
		t.Helper()
		_, id := insertPublisherOffer(t, db, maker, provider, "percentage", "USD", name, keywords)
		if _, err := db.Pool.Exec(context.Background(), "UPDATE offers SET category='email-newsletter' WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	adjacent := add("none", "InboxPilot", []string{"templates", "productivity"})
	add("stripe", "Unconnected", []string{"templates", "productivity"})
	payload := map[string]any{"context": "A tutorial on email marketing for small businesses"}
	search := func() map[string]any {
		t.Helper()
		rec, body := doSiteJSON(t, r, http.MethodPost, "/v1/revenue/opportunities", key, payload)
		if rec.Code != http.StatusOK {
			t.Fatalf("opportunities: %d %v", rec.Code, body)
		}
		return body
	}
	checkAdjacent := func(body map[string]any) {
		t.Helper()
		suggestions, _ := body["adjacent_opportunities"].([]any)
		if len(suggestions) != 1 {
			t.Fatalf("expected just the eligible adjacent offer: %v", body)
		}
		item := suggestions[0].(map[string]any)
		if item["offer_id"] != adjacent || item["relationship"] != "topic_alias" || item["reason"] == "" || item["relevance"].(float64) >= relevanceThreshold {
			t.Fatalf("unexpected adjacent offer: %v", item)
		}
	}
	before := search()
	if before["status"] != "no_match" || before["adjacent_opportunities"] != nil {
		t.Fatalf("default behavior changed: %v", before)
	}
	payload["include_adjacent"] = true
	after := search()
	checkAdjacent(after)
	delete(after, "adjacent_opportunities")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("adjacent changed exact results: %v vs %v", before, after)
	}
	rec, body := doSiteJSON(t, r, http.MethodPost, "/v1/placements", key, map[string]any{
		"offer_id": adjacent, "context": payload["context"],
		"surface_url": "https://adjacent.example/article", "copy": "Review this product for your newsletter.",
	})
	if rec.Code != http.StatusConflict || body["reason"] != "offer_ineligible" {
		t.Fatalf("prepare accepted a suggestion: %d %v", rec.Code, body)
	}
	putStepModes(t, r, key, map[string]any{"offer_match": "ask"})
	rec, body = doSiteJSON(t, r, http.MethodPost, "/v1/revenue/opportunities", key, payload)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("ask: %d %v", rec.Code, body)
	}
	result := approveStep(t, r, body["approval_id"].(string))["result"].(map[string]any)
	checkAdjacent(result)
	if result["status"] != "no_match" {
		t.Fatalf("replay changed no_match: %v", result)
	}
	putStepModes(t, r, key, map[string]any{"offer_match": "auto"})

	payload["context"] = "A tutorial on gardening with tomatoes and soil"
	unrelated := search()
	delete(payload, "include_adjacent")
	if defaultUnrelated := search(); !reflect.DeepEqual(unrelated, defaultUnrelated) {
		t.Fatalf("opt-in changed unrelated results: %v vs %v", unrelated, defaultUnrelated)
	}

	payload["context"] = "A tutorial on email marketing for small businesses"
	payload["include_adjacent"] = true
	for _, name := range []string{"Small Businesses One", "Small Businesses Two", "Small Businesses Three", "Small Businesses Four"} {
		add("none", name, []string{"email", "marketing"})
	}
	for _, name := range []string{"Delivery One", "Delivery Two"} {
		add("none", name, []string{"templates", "productivity"})
	}
	capped := search()
	if capped["status"] != "matched" || len(capped["opportunities"].([]any)) != 4 || len(capped["adjacent_opportunities"].([]any)) != 1 {
		t.Fatalf("expected four exact and one adjacent: %v", capped)
	}
}

func TestAdjacentMakerOfferUsesProductCategory(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	_, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	_, _, key := signupPublisher(t, r, "maker-adjacent@example.com", "maker-adjacent.example")
	maker := insertPublisherMaker(t, db)
	product, err := db.CreateProduct(ctx, &database.Product{
		MakerID: maker, Name: "InboxPilot", Tagline: "email inbox tool",
		WebsiteURL: "https://inboxpilot.example.com", ProductType: "saas",
		PaymentProvider: "none", PrimaryCategory: "email-newsletter",
		Keywords: []string{"templates", "productivity"},
	})
	if err != nil {
		t.Fatal(err)
	}
	offer, err := db.CreateOffer(ctx, &database.Offer{
		ProductID: product, CommissionType: "percentage", CommissionValue: 30, CommissionCurrency: "USD",
		CookieDurationDays: 30, RefundWindowDays: 30, LandingURL: "https://inboxpilot.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateOfferStatus(ctx, offer, "listed"); err != nil {
		t.Fatal(err)
	}
	for _, category := range []string{"email-newsletter", "email and newsletters", "newsletter"} {
		t.Run(category, func(t *testing.T) {
			if _, err := db.Pool.Exec(ctx, "UPDATE products SET primary_category=$2 WHERE id=$1", product, category); err != nil {
				t.Fatal(err)
			}
			rec, body := doSiteJSON(t, r, http.MethodPost, "/v1/revenue/opportunities", key, map[string]any{
				"context": "A tutorial on email marketing for small businesses", "include_adjacent": true,
			})
			suggestions, _ := body["adjacent_opportunities"].([]any)
			if rec.Code != http.StatusOK || body["status"] != "no_match" || len(suggestions) != 1 {
				t.Fatalf("expected a review-only suggestion for the maker offer: %d %v", rec.Code, body)
			}
			if item := suggestions[0].(map[string]any); item["offer_id"] != offer || item["relationship"] != "topic_alias" {
				t.Fatalf("unexpected suggestion: %v", item)
			}
		})
	}
}
