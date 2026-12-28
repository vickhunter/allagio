package orp

import (
	"math"
	"slices"
	"strings"
)

const (
	weakestFit   = 0.4
	lowestScore  = 40
	neutralScore = 55
	bestScore    = 99
	exactScore   = 100
	// fullFit is how many rare words make a full fit, so that a long draft
	// does not need every word matched.
	fullFit = 4
	// broadWeight is how much a broad word counts, compared with a topic word.
	broadWeight  = 0.3
	citedWords   = 4
	defaultLimit = 3
)

// Listing is one thing a search can return.
type Listing struct {
	// Text holds the public words a request is compared with.
	Text string
	// Name is set when a request equal to it must find this listing first.
	Name string
	// Card builds the result without its fit, or reports that it cannot be shown.
	Card func() (map[string]any, bool)
}

type rankedListing struct {
	Listing
	index   int
	exact   bool
	weight  float64
	covered float64
	matched []string
}

// Rank returns the cards that fit the request, best first. A word counts more
// the fewer listings contain it, so "vpn" decides and "affiliate" does not. A
// broad word such as "software" counts little, and is not enough by itself when
// the request also names a topic.
// Listings that fit far less than the best one are left out. Equal fits keep
// the given order. The score says how much of the request a listing covers. An
// empty request returns every listing with a neutral fit.
func Rank(request string, listings []Listing, limit int) []any {
	if limit <= 0 {
		limit = defaultLimit
	}
	var ranked []rankedListing
	if strings.TrimSpace(request) == "" {
		for i, listing := range listings {
			ranked = append(ranked, rankedListing{Listing: listing, index: i})
		}
	} else {
		ranked = rankByWords(request, listings)
	}
	items := []any{}
	for _, one := range ranked {
		if len(items) == limit {
			break
		}
		card, ok := one.Card()
		if !ok {
			continue
		}
		score, reason := one.fit()
		card["fit"] = map[string]any{"score": score, "reasons": []any{reason}}
		items = append(items, card)
	}
	return items
}

// Match is a listing that fits a request, by its place in the given list.
type Match struct {
	Index int
	Score int
	Words []string
}

// Matches returns every listing that fits the request, best first, with the
// words they share. Unlike Rank, it finds nothing for an empty request.
func Matches(request string, listings []Listing) []Match {
	var matches []Match
	for _, one := range rankByWords(request, listings) {
		score, _ := one.fit()
		matches = append(matches, Match{Index: one.index, Score: score, Words: one.matched[:min(len(one.matched), citedWords)]})
	}
	return matches
}

func rankByWords(request string, listings []Listing) []rankedListing {
	words := matchWords(request)
	strengths := make([][]float64, len(listings))
	listingsWith := make([]int, len(words))
	for i, listing := range listings {
		text := newSearchText(listing.Text)
		strengths[i] = make([]float64, len(words))
		for w, word := range words {
			strengths[i][w] = text.strength(word)
			if strengths[i][w] > 0 {
				listingsWith[w]++
			}
		}
	}
	asked := 0.0
	weights := make([]float64, len(words))
	isTopic := func(word string) bool { return !broad[word] && !broad[singular(word)] }
	for w, word := range words {
		weights[w] = rarity(listingsWith[w], len(listings))
		if !isTopic(word) {
			weights[w] *= broadWeight
		}
		asked += weights[w]
	}
	asked = min(asked, fullFit)
	hasTopic := slices.ContainsFunc(words, isTopic)
	var ranked []rankedListing
	best := 0.0
	for i, listing := range listings {
		one := rankedListing{Listing: listing, index: i, exact: listing.Name != "" && strings.EqualFold(strings.TrimSpace(listing.Name), strings.TrimSpace(request))}
		for w, strength := range strengths[i] {
			if strength > 0 {
				one.weight += strength * weights[w]
				one.matched = append(one.matched, words[w])
			}
		}
		if hasTopic && !slices.ContainsFunc(one.matched, isTopic) {
			one.weight, one.matched = 0, nil
		}
		if one.weight > 0 {
			one.covered = min(one.weight/asked, 1)
		}
		best = max(best, one.weight)
		if one.exact || one.weight > 0 {
			ranked = append(ranked, one)
		}
	}
	ranked = slices.DeleteFunc(ranked, func(one rankedListing) bool {
		return !one.exact && one.weight < weakestFit*best
	})
	slices.SortStableFunc(ranked, func(a, b rankedListing) int {
		if a.exact != b.exact {
			if a.exact {
				return -1
			}
			return 1
		}
		switch {
		case a.weight > b.weight:
			return -1
		case a.weight < b.weight:
			return 1
		default:
			return 0
		}
	})
	return ranked
}

// rarity is 1 for a word in at most one listing and close to 0 for a word in
// all of them.
func rarity(with, total int) float64 {
	if with <= 1 {
		return 1
	}
	return math.Log(float64(total+1)/float64(with)) / math.Log(float64(total+1))
}

func (r rankedListing) fit() (int, string) {
	switch {
	case r.exact:
		return exactScore, clipRunes("Exact name: "+strings.TrimSpace(r.Name)+".", 200)
	case len(r.matched) == 0:
		return neutralScore, "Listed. The request names no topic."
	default:
		return lowestScore + int(math.Round(r.covered*(bestScore-lowestScore))), citeWords(r.matched)
	}
}
