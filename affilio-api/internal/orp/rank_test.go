package orp

import (
	"slices"
	"testing"
)

func textListings(texts ...string) []Listing {
	listings := make([]Listing, len(texts))
	for i, text := range texts {
		listings[i] = Listing{Text: text, Card: func() (map[string]any, bool) { return map[string]any{"text": text}, true }}
	}
	return listings
}

func rankedTexts(items []any) []string {
	texts := make([]string, len(items))
	for i, item := range items {
		texts[i], _ = item.(map[string]any)["text"].(string)
	}
	return texts
}

func TestRank(t *testing.T) {
	programs := []string{"design affiliate program", "travel affiliate program", "vpn affiliate program", "music affiliate program"}
	for _, tc := range []struct {
		name, request string
		listings      []string
		want          []string
	}{
		{"a rare word decides", "affiliate program for vpn", programs, []string{"vpn affiliate program"}},
		{"a common word still finds everything", "affiliate", programs, programs},
		{"a whole word beats part of a word", "land", []string{"landing pages", "land surveys"}, []string{"land surveys", "landing pages"}},
		{"equal fits keep the order", "travel", []string{"travel b", "travel a"}, []string{"travel b", "travel a"}},
		{"nothing fits", "gardening", programs, []string{}},
		{"fillers alone find nothing", "what about this", programs, []string{}},
		{"an empty request lists everything", " ", programs, programs},
	} {
		if got := rankedTexts(Rank(tc.request, textListings(tc.listings...), 5)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRankPutsAnExactNameFirst(t *testing.T) {
	listings := textListings("notes app for notes", "notes")
	listings[1].Name = "Notes"
	items := Rank("notes", listings, 5)
	first := items[0].(map[string]any)
	if first["text"] != "notes" || first["fit"].(map[string]any)["score"] != exactScore {
		t.Fatalf("items %v", items)
	}
}

func TestRankSkipsCardsThatCannotBeShown(t *testing.T) {
	listings := textListings("notes one", "notes two")
	listings[0].Card = func() (map[string]any, bool) { return nil, false }
	if got := rankedTexts(Rank("notes", listings, 1)); !slices.Equal(got, []string{"notes two"}) {
		t.Fatalf("items %v", got)
	}
}

func TestRankScoresHowMuchOfTheRequestFits(t *testing.T) {
	listings := textListings("vpn program", "vpn affiliate program", "design program", "tax tools")
	score := func(request string) int {
		return Rank(request, listings, 1)[0].(map[string]any)["fit"].(map[string]any)["score"].(int)
	}
	if full := score("vpn"); full != bestScore {
		t.Errorf("a full fit scored %d", full)
	}
	if partial := score("tax lawyer boston availability"); partial <= lowestScore || partial > 60 {
		t.Errorf("one word of four scored %d", partial)
	}
}
