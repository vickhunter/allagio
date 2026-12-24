package handlers

import (
	"context"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
)

const relatedOfferReason = "Related, not an exact match"
const relatedOfferLimit = 3

func findRelatedOffers(ctx context.Context, db *database.DB, filters database.PublicOfferFilters) ([]database.MarketplaceOffer, error) {
	if filters.Category != "" {
		filters.Query = ""
		return db.SearchRelatedPublicOffers(ctx, relatedOfferLimit, filters, catalogtax.RelatedCategories(filters.Category))
	}
	var categories []string
	for _, topic := range catalogtax.TopicCategories(filters.Query) {
		categories = append(categories, topic)
		categories = append(categories, catalogtax.RelatedCategories(topic)...)
	}
	return db.SearchRelatedPublicOffers(ctx, relatedOfferLimit, filters, categories)
}

func marketRelatedHTML(offers []database.MarketplaceOffer, q, category, trust string, related bool) string {
	if q == "" && category == "" {
		return ""
	}
	if !related {
		v := url.Values{"related": {"1"}}
		for name, value := range map[string]string{"q": q, "category": category, "trust": trust} {
			if value != "" {
				v.Set(name, value)
			}
		}
		return `<p><a href="/marketplace/?` + template.HTMLEscapeString(v.Encode()) + `">Explore related categories</a></p>`
	}
	if len(offers) == 0 {
		return `<p role="status">No related offers found.</p>`
	}
	var b strings.Builder
	b.WriteString(`<section aria-label="Related offers"><h2>Related offers</h2><ul>`)
	for _, offer := range offers {
		fmt.Fprintf(&b, `<li><a href="/marketplace/%s">%s</a><p>%s</p></li>`,
			url.PathEscape(offer.OfferID), template.HTMLEscapeString(offer.ProductName), relatedOfferReason)
	}
	b.WriteString(`</ul></section>`)
	return b.String()
}
