package orp

import (
	"slices"
	"testing"
)

func TestSearchTextMatching(t *testing.T) {
	listing := newSearchText("Weekly email about AI tools and SEO", "web.article", spaceKindWords["web.article"])
	for _, tc := range []struct {
		request string
		want    []string
	}{
		{"AI", []string{"ai"}},
		{"seo!", []string{"seo"}},
		{"blogs", []string{"blogs"}},
		{"tool", []string{"tool"}},
		{"ail", nil},
		{"I have a post for you", []string{"post"}},
		{"il mio blog", []string{"blog"}},
	} {
		if got := listing.matching(matchWords(tc.request)); !slices.Equal(got, tc.want) {
			t.Errorf("%q matched %v, want %v", tc.request, got, tc.want)
		}
	}
}

func TestSearchTextMatchesSingularAndPlural(t *testing.T) {
	listing := newSearchText("Slot in an app", "For devs")
	if got := listing.matching(matchWords("apps dev")); !slices.Equal(got, []string{"apps", "dev"}) {
		t.Fatalf("matched %v", got)
	}
}

func TestScoreOfferNeedsAWordThatCounts(t *testing.T) {
	terms := map[string]any{"title": "Mention swap", "kind": "swap"}
	if _, _, ok := ScoreOffer(terms, "the"); ok {
		t.Fatal("a filler word matched")
	}
	if _, _, ok := ScoreOffer(terms, ""); !ok {
		t.Fatal("an empty text must list every offer")
	}
}

func TestSuggestAllows(t *testing.T) {
	for _, tc := range []struct {
		req  SuggestRequest
		kind string
		want bool
	}{
		{SuggestRequest{}, "partnership", true},
		{SuggestRequest{Want: []string{"earn", "grow"}}, "partnership", true},
		{SuggestRequest{Want: []string{"earn"}}, "sponsored", true},
		{SuggestRequest{Want: []string{"earn"}}, "swap", false},
		{SuggestRequest{Want: []string{"grow"}}, "affiliate", false},
		{SuggestRequest{Kinds: []string{"swap"}}, "sponsored", false},
	} {
		if got := tc.req.Allows(tc.kind); got != tc.want {
			t.Errorf("%+v allows %s = %v", tc.req, tc.kind, got)
		}
	}
}
