package handlers

import (
	"context"
	"net/http"
	"reflect"
	"testing"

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
