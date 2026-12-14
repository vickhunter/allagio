package handlers

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

const marketResultsMarker = "{{.MarketResults}}"

func (h *HostedHandler) serveMarketplace(c *gin.Context, offerID string) {
	name := "marketplace.html"
	src, err := os.ReadFile(filepath.Join(h.AssetsPath, name))
	if err != nil {
		h.writeLandingUnavailable(c, name)
		return
	}
	view := h.landingView()
	status := http.StatusOK
	q, category, trust := strings.TrimSpace(c.Query("q")), strings.TrimSpace(c.Query("category")), marketTrust(c.Query("trust"))
	if strings.Contains(string(src), marketResultsMarker) {
		block, code := h.marketBlock(c, offerID)
		status = code
		view["MarketResults"] = template.HTML(block)
		view["MarketTrust"] = trust
	}
	body, err := executeLandingTemplate(name, src, view)
	if err != nil {
		h.writeLandingUnavailable(c, name)
		return
	}
	html := applyMarketQuery(string(body), q, category)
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
		return marketListHTML(nil, q, category, trust, ""), http.StatusOK
	}
	after, code := decodeOfferCursor(c.Query("cursor"), trust, q, category)
	if code != "" {
		after = nil
	}
	offers, err := h.DB.SearchPublicOffers(c.Request.Context(), 51, q, trust, category, after)
	if err != nil {
		return "", http.StatusOK
	}
	next := ""
	if len(offers) > 50 {
		offers = offers[:50]
		cursor := encodeOfferCursor(trust, q, category, offers[len(offers)-1])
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
			next = "/marketplace/?" + v.Encode()
		}
	}
	return marketListHTML(offers, q, category, trust, next), http.StatusOK
}

func (h *HostedHandler) marketOfferBlock(c *gin.Context, id string) (string, int) {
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

func marketTrust(raw string) string {
	switch strings.TrimSpace(raw) {
	case "verified", "joined", "unverified":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

func applyMarketQuery(html, q, category string) string {
	html = strings.Replace(html,
		`id="offer-q" name="q" type="search" value=""`,
		`id="offer-q" name="q" type="search" value="`+template.HTMLEscapeString(q)+`"`,
		1)
	if catalogtax.Known(category) {
		needle := `<option value="` + category + `">`
		html = strings.Replace(html, needle, `<option value="`+category+`" selected>`, 1)
	}
	return html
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

func marketListHTML(offers []database.MarketplaceOffer, q, category, trust, next string) string {
	filtering := q != "" || category != "" || trust != ""
	if len(offers) == 0 {
		if !filtering {
			return `<p role="status">No offers are listed yet.</p>`
		}
		return `<div data-empty-filters role="status"><p>` + marketEmptyCopy(q, category, trust) + `</p><p>Clear the filters to see every offer.</p><p><a href="/marketplace/">Clear filters</a></p></div>`
	}
	var b strings.Builder
	b.WriteString(`<ul data-market-server="1">`)
	for _, offer := range offers {
		b.WriteString(marketListCard(offer))
	}
	b.WriteString(`</ul>`)
	if next != "" {
		fmt.Fprintf(&b, `<p><a href="%s">Load more</a></p>`, template.HTMLEscapeString(next))
	}
	return b.String()
}

func marketListCard(offer database.MarketplaceOffer) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<li><h2><a href="/marketplace/%s">%s</a></h2>`, url.PathEscape(offer.OfferID), template.HTMLEscapeString(offer.ProductName))
	paragraph := func(value string) {
		if value = strings.TrimSpace(value); value != "" {
			fmt.Fprintf(&b, "<p>%s</p>", template.HTMLEscapeString(value))
		}
	}
	link := func(raw, label string) {
		u, err := url.Parse(raw)
		if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
			fmt.Fprintf(&b, `<p><a href="%s">%s</a></p>`, template.HTMLEscapeString(u.String()), label)
		}
	}
	switch offer.ListingTrust {
	case "verified":
		paragraph("Verified")
	case "joined":
		paragraph("Affiliate link on file")
	default:
		paragraph("Listed by Allagio from public program info. Not a partner of Allagio.")
	}
	paragraph(offer.ProductTagline)
	paragraph(offer.MakerName)
	switch offer.ListingTrust {
	case "joined":
		paragraph("Not open for publisher placement yet.")
	case "unverified":
		link(offer.SourceURL, "Program page")
		if quote := strings.TrimSpace(offer.CommissionText); quote != "" {
			b.WriteString("<blockquote>")
			paragraph("“" + quote + "”")
			if strings.HasPrefix(offer.CommissionSource, "https://") {
				link(offer.CommissionSource, "Quoted from the program page")
			} else if source := strings.TrimSpace(offer.CommissionSource); !strings.HasPrefix(strings.ToLower(source), "javascript:") && !strings.HasPrefix(strings.ToLower(source), "data:") {
				paragraph(source)
			}
			b.WriteString("</blockquote>")
		}
	}
	if offer.LastChecked != nil {
		checked := offer.LastChecked.UTC()
		fmt.Fprintf(&b, `<p>Last checked <time datetime="%s">%s</time></p>`, checked.Format("2006-01-02"), checked.Format("2 Jan 2006"))
	}
	switch offer.ListingTrust {
	case "verified":
		link(offer.WebsiteURL, "Product page")
	case "unverified":
		link(offer.ApplyURL, "Apply on their page")
		claim := "/auth/login?return_to=" + url.QueryEscape("/owner/products?claim_offer="+url.QueryEscape(offer.OfferID))
		fmt.Fprintf(&b, `<p><a href="%s">Is this yours? Claim it</a></p>`, claim)
	}
	b.WriteString("</li>")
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
