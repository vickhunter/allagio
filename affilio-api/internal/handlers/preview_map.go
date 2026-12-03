package handlers

import (
	"net/url"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/services"
)

// curatedPost is one approved default-feed pairing. URL is the public post.
// Key is the catalog name needle the feed and the paste path both use.
type curatedPost struct {
	URL    string
	Key    string
	Needle string
}

// curatedPosts is the only post-to-offer map. The paste path and
// GET /api/preview/default-offers both read it. The client does not keep a copy.
var curatedPosts = []curatedPost{
	{URL: "https://www.victormotricala.it/ai/connettori-plugin-claude", Key: "brevo", Needle: "brevo"},
	{URL: "https://www.victormotricala.it/ai/cursor-meetup-h-farm", Key: "later", Needle: "later"},
	{URL: "https://www.victormotricala.it/ai/qwen-4-max", Key: "leadpages", Needle: "leadpages"},
	{URL: "https://www.victormotricala.it/ai/mcp-server", Key: "instapage", Needle: "instapage"},
	{URL: "https://x.com/VictorMotricala/status/2120200364754432397", Key: "elevenlabs", Needle: "elevenlabs"},
}

func curatedPostFor(raw string) (curatedPost, bool) {
	key := canonicalPostKey(raw)
	if key == "" {
		return curatedPost{}, false
	}
	for _, post := range curatedPosts {
		if canonicalPostKey(post.URL) == key {
			return post, true
		}
	}
	return curatedPost{}, false
}

// canonicalPostKey drops the query, the fragment, a trailing slash, and a
// leading www. x.com and twitter.com are the same host. The comparison is
// case-insensitive.
func canonicalPostKey(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(strings.Trim(parsed.Hostname(), ".")), "www.")
	if host == "twitter.com" {
		host = "x.com"
	}
	path := strings.Trim(parsed.Path, "/")
	path = strings.ToLower(path)
	if path == "" {
		return "https://" + host
	}
	return "https://" + host + "/" + path
}

func joinedOfferByNeedle(offers []database.MarketplaceOffer, needle string) *previewOffer {
	needle = strings.ToLower(strings.TrimSpace(needle))
	if needle == "" {
		return nil
	}
	for _, offer := range offers {
		if !strings.Contains(strings.ToLower(offer.ProductName), needle) {
			continue
		}
		if card := previewOfferCard(offer); card != nil {
			return card
		}
	}
	return nil
}

// lexicalJoinedOffer returns the highest joined offer that clears the
// relevance floor. A weaker overlap is no offer.
func lexicalJoinedOffer(text string, offers []database.MarketplaceOffer) *previewOffer {
	if len(offers) == 0 {
		return nil
	}
	terms := make([]services.OfferTerms, len(offers))
	for i, offer := range offers {
		terms[i] = services.OfferTerms{
			Name:     offer.ProductName,
			Tagline:  offer.ProductTagline,
			Category: offer.PrimaryCategory,
			Keywords: offer.Keywords,
			Tags:     offer.Tags,
		}
	}
	for _, hit := range services.RankPageOffers(text, terms) {
		if hit.Relevance < services.RelevanceFloor {
			continue
		}
		if card := previewOfferCard(offers[hit.Index]); card != nil {
			return card
		}
	}
	return nil
}
