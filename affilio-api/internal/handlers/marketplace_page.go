package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

const (
	marketResultsMarker = "<!--market-results-->"
	marketTrustMarker   = "<!--market-trust-->"
	marketResultsSlot   = "<template data-market-results></template>"
	marketTrustSlot     = "<template data-market-trust></template>"

	// These lines are the same as in ui/landing/src/marketplace/trust.mjs.
	ownedHeading     = "Offers from their owners"
	ownedNote        = "The people behind these listed them here, so your agent can deal with them."
	noOwned          = "No owner has an offer here yet."
	collectedHeading = "Affiliate programs we collected"
	collectedNote    = "Allagio found these on public pages. The companies didn’t list them here and may not know Allagio, so there is nobody to negotiate with. You apply on their own site, and they pay you."
)

func (h *HostedHandler) serveMarketplace(c *gin.Context, offerID string) {
	name := "marketplace.html"
	src, err := os.ReadFile(filepath.Join(h.AssetsPath, name))
	if err != nil {
		h.writeLandingUnavailable(c, name)
		return
	}
	src = bytes.ReplaceAll(src, []byte(marketResultsMarker), []byte(marketResultsSlot))
	src = bytes.ReplaceAll(src, []byte(marketTrustMarker), []byte(marketTrustSlot))
	body, err := executeLandingTemplate(name, src, h.landingView())
	if err != nil {
		h.writeLandingUnavailable(c, name)
		return
	}
	html := string(body)
	status := http.StatusOK
	if strings.Contains(html, marketResultsSlot) {
		block, code := h.marketBlock(c, offerID)
		status = code
		html = strings.Replace(html, marketResultsSlot, block, 1)
		html = strings.Replace(html, marketTrustSlot, marketTrustMarker, 1)
		html = applyMarketQuery(html, strings.TrimSpace(c.Query("q")), strings.TrimSpace(c.Query("category")), marketTrust(c.Query("trust")))
	}
	c.Data(status, "text/html; charset=utf-8", stampLandingLinks([]byte(html), landingSourceFrom(c)))
}

func (h *HostedHandler) marketBlock(c *gin.Context, offerID string) (string, int) {
	if h.DB == nil {
		return "", http.StatusOK
	}
	if offerID != "" {
		return h.marketOfferBlock(c, offerID)
	}
	q := strings.TrimSpace(c.Query("q"))
	category := strings.TrimSpace(c.Query("category"))
	trust := marketTrust(c.Query("trust"))
	if category != "" && !catalogtax.Known(category) {
		return marketListHTML(nil, q, category, trust, "", true), http.StatusOK
	}
	filters := database.PublicOfferFilters{Query: q, Trust: trust, Category: category}
	after, code := decodeOfferCursor(c.Query("cursor"), filters)
	if code != "" {
		after = nil
	}
	offers, err := h.DB.SearchPublicOffers(c.Request.Context(), 51, filters, after)
	if err != nil {
		return "", http.StatusOK
	}
	next := ""
	includeRelated := c.Query("related") == "1"
	if len(offers) > 50 {
		offers = offers[:50]
		cursor := encodeOfferCursor(filters, offers[len(offers)-1])
		if cursor != "" {
			v := url.Values{}
			if q != "" {
				v.Set("q", q)
			}
			if category != "" {
				v.Set("category", category)
			}
			if trust != "" {
				v.Set("trust", trust)
			}
			v.Set("cursor", cursor)
			if includeRelated {
				v.Set("related", "1")
			}
			next = "/marketplace/?" + v.Encode()
		}
	}
	block := marketListHTML(offers, q, category, trust, next, after == nil)
	if after == nil {
		var related []database.MarketplaceOffer
		if includeRelated {
			related, err = findRelatedOffers(c.Request.Context(), h.DB, filters)
			if err != nil {
				return block, http.StatusOK
			}
		}
		block += marketRelatedHTML(related, q, category, trust, includeRelated)
	}
	return block, http.StatusOK
}

func (h *HostedHandler) marketOfferBlock(c *gin.Context, id string) (string, int) {
	if strings.HasPrefix(id, requestPrefix) {
		return h.marketRequestBlock(c, id)
	}
	if !validOfferID(id) {
		return marketMissingHTML(), http.StatusNotFound
	}
	offer, err := h.DB.GetPublicOffer(c.Request.Context(), id)
	if errors.Is(err, database.ErrOfferNotFound) {
		return marketMissingHTML(), http.StatusNotFound
	}
	if err != nil {
		return "", http.StatusOK
	}
	return marketOfferHTML(offer), http.StatusOK
}

// marketRequestBlock shows a request to readers without scripts. It is only
// up for a while, so search engines leave it out.
func (h *HostedHandler) marketRequestBlock(c *gin.Context, id string) (string, int) {
	c.Header("X-Robots-Tag", "noindex")
	request, found, err := h.DB.ShownRequest(c.Request.Context(), id, time.Now())
	if err != nil {
		return "", http.StatusOK
	}
	if !found {
		return `<div role="status"><p>This request is no longer listed.</p><p><a href="/marketplace/">Marketplace</a></p></div>`, http.StatusNotFound
	}
	var asks requestBody
	if err := json.Unmarshal(request.Body, &asks); err != nil {
		return "", http.StatusOK
	}
	return fmt.Sprintf(`<article data-offer-page="1"><p>Request, not an offer</p><h1>%s</h1><p>%s</p><h2>In return</h2><p>%s</p></article>`,
		template.HTMLEscapeString(asks.Title), template.HTMLEscapeString(asks.LookingFor), template.HTMLEscapeString(asks.Gives)), http.StatusOK
}

func marketTrust(raw string) string {
	switch strings.TrimSpace(raw) {
	case "verified", "joined", "unverified":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

func applyMarketQuery(html, q, category, trust string) string {
	html = strings.Replace(html,
		`id="offer-q" name="q" type="search" value=""`,
		`id="offer-q" name="q" type="search" value="`+template.HTMLEscapeString(q)+`"`,
		1)
	if catalogtax.Known(category) {
		needle := `<option value="` + category + `">`
		html = strings.Replace(html, needle, `<option value="`+category+`" selected>`, 1)
	}
	hidden := ""
	if trust == "verified" || trust == "joined" || trust == "unverified" {
		hidden = `<input type="hidden" name="trust" value="` + trust + `">`
	}
	return strings.Replace(html, marketTrustMarker, hidden, 1)
}

func marketEmptyCopy(q, category, trust string) string {
	switch {
	case q != "":
		return "No offers match this search."
	case category != "":
		return "No offers in this category."
	case trust == "verified":
		return "No verified offers."
	case trust == "joined":
		return "No joined offers."
	default:
		return "No offers match these filters."
	}
}

func writeMarketShelf(b *strings.Builder, heading, note string, offers []database.MarketplaceOffer) {
	fmt.Fprintf(b, `<h2>%s</h2><p>%s</p><ul data-market-server="1">`, heading, note)
	for _, offer := range offers {
		fmt.Fprintf(b, `<li><a href="/marketplace/%s">%s</a></li>`, url.PathEscape(offer.OfferID), template.HTMLEscapeString(offer.ProductName))
	}
	b.WriteString(`</ul>`)
}

func marketListHTML(offers []database.MarketplaceOffer, q, category, trust, next string, first bool) string {
	filtering := q != "" || category != "" || trust != ""
	if len(offers) == 0 {
		if !filtering {
			return ""
		}
		return `<div data-empty-filters role="status"><p>` + marketEmptyCopy(q, category, trust) + `</p><p>Clear the filters to see every offer.</p><p><a href="/marketplace/">Clear filters</a></p></div>`
	}
	var b strings.Builder
	var owned, collected []database.MarketplaceOffer
	for _, offer := range offers {
		if offer.Collected() {
			collected = append(collected, offer)
		} else {
			owned = append(owned, offer)
		}
	}
	switch {
	case len(owned) > 0:
		writeMarketShelf(&b, ownedHeading, ownedNote, owned)
	case !filtering && first:
		fmt.Fprintf(&b, `<h2>%s</h2><p>%s</p>`, ownedHeading, noOwned)
	}
	if len(collected) > 0 {
		writeMarketShelf(&b, collectedHeading, collectedNote, collected)
	}
	if next != "" {
		fmt.Fprintf(&b, `<p><a href="%s">Next page</a></p>`, template.HTMLEscapeString(next))
	}
	return b.String()
}

func marketMissingHTML() string {
	return `<div role="status"><p>That offer is not listed.</p><p><a href="/marketplace/">All offers</a></p></div>`
}

func marketOfferHTML(offer database.MarketplaceOffer) string {
	var b strings.Builder
	b.WriteString(`<article data-offer-page="1">`)
	fmt.Fprintf(&b, `<h1>%s</h1>`, template.HTMLEscapeString(offer.ProductName))
	if name := strings.TrimSpace(offer.MakerName); name != "" {
		fmt.Fprintf(&b, `<p>Maker. %s</p>`, template.HTMLEscapeString(name))
	}
	if tagline := strings.TrimSpace(offer.ProductTagline); tagline != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, template.HTMLEscapeString(tagline))
	}
	if label := categoryLabel(offer.Category); label != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, template.HTMLEscapeString(label))
	}
	if history := offer.PlacementHistory; history != nil && history.VerifiedPlacements90d > 0 {
		noun := "placements"
		if history.VerifiedPlacements90d == 1 {
			noun = "placement"
		}
		fmt.Fprintf(&b, `<p>%d verified %s in the last %d days</p>`, history.VerifiedPlacements90d, noun, history.WindowDays)
	}
	commission := offerCommissionLine(offer)
	cookie := dayPhrase(offer.CookieDurationDays)
	refund := dayPhrase(offer.RefundWindowDays)
	terms := strings.TrimSpace(offer.Terms)
	if commission != "" || cookie != "" || refund != "" || terms != "" {
		b.WriteString(`<h2>Terms</h2>`)
		if commission != "" {
			fmt.Fprintf(&b, `<p>Commission. %s</p>`, template.HTMLEscapeString(commission))
		}
		if cookie != "" {
			fmt.Fprintf(&b, `<p>Cookie window. %s</p>`, template.HTMLEscapeString(cookie))
		}
		if refund != "" {
			fmt.Fprintf(&b, `<p>Refund window. %s</p>`, template.HTMLEscapeString(refund))
		}
		if terms != "" {
			fmt.Fprintf(&b, `<p>%s</p>`, template.HTMLEscapeString(terms))
		}
	}
	if quote := strings.TrimSpace(offer.CommissionText); quote != "" {
		fmt.Fprintf(&b, `<h2>Quote</h2><blockquote><p>%s</p></blockquote>`, template.HTMLEscapeString(quote))
	}
	fmt.Fprintf(&b, `<h2>How an agent takes this</h2><pre>%s</pre><p>browse_offers lists this offer. join_offer takes it for a publisher site.</p>`, template.HTMLEscapeString(agentTakeCall(offer.OfferID)))
	b.WriteString(`</article>`)
	return b.String()
}

func categoryLabel(slug string) string {
	for _, item := range catalogtax.All() {
		if item.Slug == slug {
			return item.Label
		}
	}
	return ""
}

func offerCommissionLine(offer database.MarketplaceOffer) string {
	if offer.CommissionValue <= 0 {
		return ""
	}
	value := strconv.FormatFloat(offer.CommissionValue, 'f', -1, 64)
	if offer.CommissionType == "percentage" {
		return value + "%"
	}
	if strings.TrimSpace(offer.CommissionCurrency) != "" {
		return strings.TrimSpace(offer.CommissionCurrency) + " " + value
	}
	return value
}

func dayPhrase(days int) string {
	if days <= 0 {
		return ""
	}
	return strconv.Itoa(days) + " days"
}

func agentTakeCall(id string) string {
	return "join_offer\n{\"offer_id\":" + strconv.Quote(id) + "}"
}
