package handlers

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func (f *permissionFixture) matches(p party04) []map[string]any {
	f.t.Helper()
	var groups []map[string]any
	for _, group := range f.do(p, http.MethodGet, "/matches", nil, http.StatusOK)["groups"].([]any) {
		groups = append(groups, group.(map[string]any))
	}
	return groups
}

func (f *permissionFixture) onlyMatch(p party04) map[string]any {
	f.t.Helper()
	groups := f.matches(p)
	if len(groups) != 1 || len(groups[0]["matches"].([]any)) != 1 {
		f.t.Fatalf("want one match: %v", groups)
	}
	return groups[0]["matches"].([]any)[0].(map[string]any)
}

func reasons(match map[string]any, side string) []string {
	codes := []string{}
	for _, reason := range match[side].([]any) {
		codes = append(codes, reason.(map[string]any)["code"].(string))
	}
	return codes
}

func recipeBlog(changes map[string]any) map[string]any {
	space := map[string]any{
		"title": "Cooking at home", "kind": "web.article", "url": "https://kitchen.example/blog", "topics": []any{"food.recipes"},
		"audience": "1k-10k", "welcomes": []any{"sponsored"},
	}
	for name, value := range changes {
		space[name] = value
	}
	return space
}

func TestBothSidesSeeWhyTheyFit(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.listAlone(f.publisher)
	f.spaces(f.publisher, http.MethodPost, "", recipeBlog(nil), http.StatusCreated)

	place := f.onlyMatch(f.payer)
	if place["title"] != "Cooking at home" || !slices.Equal(reasons(place, "for"), []string{"words", "kind", "audience"}) || !slices.Equal(reasons(place, "against"), []string{"not_proved"}) {
		t.Fatalf("place %v", place)
	}
	if strings.Contains(mustJSON(f.matches(f.payer)[0]), "kitchen.example") {
		t.Fatal("the address is shown before a deal")
	}
	wanted := f.onlyMatch(f.publisher)
	if wanted["id"] != request || !slices.Equal(reasons(wanted, "for"), []string{"words", "kind", "price"}) || len(reasons(wanted, "against")) != 0 {
		t.Fatalf("request %v", wanted)
	}

	f.permit(f.publisher, map[string]any{"min_price": usd(9000)})
	if low := f.onlyMatch(f.publisher); low["level"] != "far" || !slices.Contains(reasons(low, "against"), "below_lowest") {
		t.Fatalf("a price under the owner's lowest %v", low)
	}
}

func TestAnotherKindOfPlaceIsFarOff(t *testing.T) {
	f := setupPermissions(t)
	f.listed(f.payer, "Blog mention for a recipe app")
	f.spaces(f.publisher, http.MethodPost, "", recipeBlog(map[string]any{"kind": "newsletter.issue", "url": "", "audience": "", "topics": []any{"food"}, "welcomes": []any{"swap"}}), http.StatusCreated)
	match := f.onlyMatch(f.payer)
	if match["level"] != "far" || !slices.Equal(reasons(match, "against"), []string{"other_kind", "topics", "not_welcome", "not_proved", "no_audience"}) {
		t.Fatalf("match %v", match)
	}
}

func TestNotForMeHidesAMatchUntilTheOwnerWantsItBack(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.spaces(f.publisher, http.MethodPost, "", recipeBlog(nil), http.StatusCreated)
	match := f.onlyMatch(f.payer)
	f.do(f.publisher, http.MethodPost, "/matches/"+request+"/hide", map[string]any{"match": match["id"]}, http.StatusNotFound)
	f.do(f.payer, http.MethodPost, "/matches/"+request+"/hide", map[string]any{"match": match["id"]}, http.StatusOK)
	if group := f.matches(f.payer)[0]; len(group["matches"].([]any)) != 0 || group["hidden"] != 1.0 || group["looked_at"] != 1.0 {
		t.Fatalf("hidden %v", group)
	}
	f.do(f.payer, http.MethodPost, "/matches/"+request+"/show", nil, http.StatusOK)
	f.onlyMatch(f.payer)
}

func TestAnAnsweredRequestIsNoLongerAMatch(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.listAlone(f.publisher)
	f.spaces(f.publisher, http.MethodPost, "", recipeBlog(nil), http.StatusCreated)
	f.onlyMatch(f.publisher)
	f.request(f.publisher, http.MethodPost, "/"+request+"/answers", map[string]any{"terms": placementAnswer()}, http.StatusOK)
	if left := f.matches(f.publisher)[0]["matches"].([]any); len(left) != 0 {
		t.Fatalf("answered already: %v", left)
	}
	if left := f.matches(f.payer)[0]["matches"].([]any); len(left) != 0 {
		t.Fatalf("already in talks: %v", left)
	}
}

func TestNothingListedMeansNothingToMatch(t *testing.T) {
	f := setupPermissions(t)
	if groups := f.matches(f.payer); len(groups) != 0 {
		t.Fatalf("groups %v", groups)
	}
}

func TestAnUnreadableListingSpoilsNothing(t *testing.T) {
	f := setupPermissions(t)
	f.listed(f.payer, "Blog mention for a recipe app")
	f.listAlone(f.publisher)
	f.spaces(f.publisher, http.MethodPost, "", recipeBlog(nil), http.StatusCreated)
	broken := f.spaces(f.publisher, http.MethodPost, "", recipeBlog(map[string]any{"title": "Cooking outside", "url": "https://garden.example/blog"}), http.StatusCreated)["space"].(map[string]any)["id"]
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_spaces SET space=space || '{"topics": 7}' WHERE id=$1`, broken); err != nil {
		t.Fatal(err)
	}
	if place := f.onlyMatch(f.payer); place["title"] != "Cooking at home" {
		t.Fatalf("place %v", place)
	}
}
