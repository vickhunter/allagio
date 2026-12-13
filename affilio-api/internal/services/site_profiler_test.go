package services

import (
	"encoding/json"
	"testing"
)

func TestEnglishPlacementFitGolden(t *testing.T) {
	// In a detached worktree of 71c247f1, TestEnglishPlacementFitCapture ran
	// these paid-click and providerless handler fixtures through
	// PlacementFit(PlacementProfile(article), terms) and logged the JSON
	// encoding of [score, missing] with go test ./internal/services -run
	// '^TestEnglishPlacementFitCapture$' -count=1 -v.
	for _, tc := range []struct {
		name, article string
		terms         OfferTerms
		golden        string
	}{
		{
			"paid click",
			"Northstar devtools reviews every pull request. Northstar finds bugs before merge. This devtools note is about Northstar.",
			OfferTerms{Name: "Northstar", Category: "devtools"},
			`[83,null]`,
		},
		{
			"providerless offer",
			"InboxPilot email inbox productivity tutorial for developers",
			OfferTerms{Name: "InboxPilot", Tagline: "email inbox tool", Category: "productivity", Keywords: []string{"email", "inbox", "productivity"}},
			`[72,["tool"]]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			score, missing := PlacementFit(PlacementProfile(tc.article), tc.terms)
			got, err := json.Marshal([]any{score, missing})
			if err != nil || string(got) != tc.golden {
				t.Fatalf("fit got %s, want %s (marshal error %v)", got, tc.golden, err)
			}
		})
	}
}

func TestSiteProfileRanksTopicalOffersHigher(t *testing.T) {
	profile := BuildSiteProfile([]string{
		"How I organize my email inbox for productivity",
		"The best email tools for busy founders",
		"Inbox zero: a practical productivity guide",
	}, []string{"software", "software", "marketing"})

	emailTool := OfferTerms{
		Name: "InboxPilot", Tagline: "Email productivity for founders",
		Category: "software", Keywords: []string{"email", "inbox", "productivity"},
	}
	gameTool := OfferTerms{
		Name: "PixelQuest", Tagline: "A retro platformer adventure",
		Category: "games", Keywords: []string{"game", "retro", "platformer"},
	}
	emailScore := ScoreOfferForProfile(profile, emailTool)
	gameScore := ScoreOfferForProfile(profile, gameTool)
	if emailScore <= gameScore {
		t.Fatalf("expected topical offer to outrank unrelated one: email=%d game=%d", emailScore, gameScore)
	}
	if emailScore < 50 {
		t.Fatalf("expected strong fit score, got %d", emailScore)
	}

	order, scores := RankOffersForProfile(profile, []OfferTerms{gameTool, emailTool})
	if order[0] != 1 {
		t.Fatalf("expected email offer ranked first, got order %v scores %v", order, scores)
	}
}

func TestSiteProfileCategoryBonus(t *testing.T) {
	titles := []string{"Email productivity tips", "Inbox management for founders"}
	withCategory := BuildSiteProfile(titles, []string{"software"})
	withoutCategory := BuildSiteProfile(titles, nil)

	offer := OfferTerms{Name: "InboxPilot", Category: "software", Keywords: []string{"email", "inbox"}}
	if ScoreOfferForProfile(withCategory, offer) <= ScoreOfferForProfile(withoutCategory, offer) {
		t.Fatalf("expected category bonus to raise the score")
	}
}

func TestSiteProfileEmptyScoresZero(t *testing.T) {
	profile := BuildSiteProfile(nil, nil)
	if !profile.Empty() {
		t.Fatalf("expected empty profile")
	}
	if score := ScoreOfferForProfile(profile, OfferTerms{Name: "Anything"}); score != 0 {
		t.Fatalf("expected 0 for empty profile, got %d", score)
	}
}
