package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"affilio-api/internal/a2ui"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// PublicStats serves the aggregate counters the landing page animates.
// Counts only — no offer, product or owner fields leave this endpoint.
func (h *AgentEntry) PublicStats(c *gin.Context) {
	deals, offers, products, err := h.DB.PublicStats(c.Request.Context())
	if err != nil {
		c.Status(500)
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(200, gin.H{"deals": deals, "offers": offers, "products": products})
}

// PublicDeals is GET /v1/deals/recent — the live network wall behind the
// landing. Each row carries the deal kind, state, timing and a display label
// per party. A party is named only when the owner is directory-listed (a
// listed, live standing offer — the same consent the makers directory
// applies); everyone else is an anonymized role. Deal ids never leave:
// a public id would let anyone enumerate deal relationships.
func (h *AgentEntry) PublicDeals(c *gin.Context) {
	deals, err := h.DB.RecentORPDeals(c.Request.Context(), 24)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	local := ""
	if parsed, err := url.Parse(h.BaseURL); err == nil {
		local = parsed.Host
	}
	ownerIDs := map[string]bool{}
	for _, deal := range deals {
		if deal.OffererOwner != "" {
			ownerIDs[deal.OffererOwner] = true
		}
		if deal.AcceptorOwner != "" {
			ownerIDs[deal.AcceptorOwner] = true
		}
	}
	ids := make([]string, 0, len(ownerIDs))
	for id := range ownerIDs {
		ids = append(ids, id)
	}
	now := time.Now()
	faces, err := h.DB.PublicPartyFaces(c.Request.Context(), ids, now)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	out := make([]gin.H, 0, len(deals))
	listed := make(map[string][]gin.H)
	projectParty := func(party, owner string) gin.H {
		face := partyFace(party, owner, faces, local)
		if face["listed"] == true && party != "" {
			listed[party] = append(listed[party], face)
		}
		return face
	}
	for _, deal := range deals {
		terms, _ := decodeObject(deal.Terms)
		kind, _ := terms["kind"].(string)
		parties := 2
		if many, err := orp.DecodeMany(deal.Parties); err == nil && len(many.Seats) > 0 {
			parties = len(many.Seats)
		}
		// A deal with no acceptor seat stores the first seat's owner as a
		// fallback AcceptorOwner; without a party id there is no counterparty
		// to name, so the right side stays anonymous.
		acceptor := gin.H{"listed": false, "role": "agent"}
		if deal.AcceptorParty != "" {
			acceptor = projectParty(deal.AcceptorParty, deal.AcceptorOwner)
		}
		out = append(out, gin.H{
			"kind":       kind,
			"state":      deal.State,
			"updated_at": deal.UpdatedAt.UTC().Format(time.RFC3339),
			"parties":    parties,
			"offerer":    projectParty(deal.OffererParty, deal.OffererOwner),
			"acceptor":   acceptor,
		})
	}
	partyIDs := make([]string, 0, len(listed))
	for id := range listed {
		partyIDs = append(partyIDs, id)
	}
	histories, err := h.DB.PublicPlacementHistory(c.Request.Context(), nil, partyIDs, now)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	for id, history := range histories {
		for _, face := range listed[id] {
			face["placement_history"] = history
		}
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, gin.H{"deals": out})
}

// partyFace turns one deal party into the label the wall may show. A listed
// offer names the party; foreign parties stay "an agent" with their host.
func partyFace(party, ownerID string, faces map[string]database.PublicPartyFace, local string) gin.H {
	if host, _, ok := orp.SplitParty(party); ok && host != "" && host != local {
		return gin.H{"listed": false, "role": "agent", "host": host}
	}
	face, known := faces[ownerID]
	if !known {
		return gin.H{"listed": false, "role": "agent"}
	}
	if terms, err := decodeObject(face.ListedTerms); err == nil {
		if title := orp.TermsTitle(terms); title != "" {
			// Listed parties are named only — validated terms carry no url and
			// the directory itself exposes titles without links.
			return gin.H{"listed": true, "name": title}
		}
	}
	switch {
	case face.HasSite:
		return gin.H{"listed": false, "role": "publisher"}
	case face.HasAnyOffer:
		return gin.H{"listed": false, "role": "maker"}
	default:
		return gin.H{"listed": false, "role": "agent"}
	}
}

// PublicOffers serves the listed-offer feed so an agent can browse supply
// before joining — the same terms list_marketplace_offers shows a site, minus
// per-site ranking and tracking fields.
func (h *AgentEntry) PublicOffers(c *gin.Context) {
	trust, ok := listingTrustFilter(c)
	if !ok {
		return
	}
	category, ok := categoryFilter(c)
	if !ok {
		return
	}
	filters := database.PublicOfferFilters{Query: strings.TrimSpace(c.Query("q")), Trust: trust, Category: category}
	if !publicOfferBuyerFilters(c, &filters) {
		return
	}
	limit, after, ok := offerPage(c, filters)
	if !ok {
		return
	}
	offers, err := h.DB.SearchPublicOffers(c.Request.Context(), limit+1, filters, after)
	if err != nil {
		c.Status(500)
		return
	}
	var next any
	if len(offers) > limit {
		offers = offers[:limit]
		next = encodeOfferCursor(filters, offers[len(offers)-1])
	}
	out := make([]gin.H, 0, len(offers))
	for _, offer := range offers {
		out = append(out, publicOfferJSON(offer))
	}
	body := gin.H{"offers": out, "next_cursor": next}
	if a2ui.WantsA2UI(c.Request) {
		c.Writer.Header().Add("Vary", "Accept")
		body["a2ui_surfaces"] = offerSurfaces(offers)
	}
	if c.Query("related") == "1" && after == nil {
		related, err := findRelatedOffers(c.Request.Context(), h.DB, filters)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		items := make([]gin.H, 0, len(related))
		for _, offer := range related {
			item := publicOfferJSON(offer)
			item["reason"] = relatedOfferReason
			items = append(items, item)
		}
		body["related_offers"] = items
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(200, body)
}

func publicOfferJSON(offer database.MarketplaceOffer) gin.H {
	item := gin.H{
		"offer_id":             offer.OfferID,
		"product_name":         offer.ProductName,
		"product_tagline":      offer.ProductTagline,
		"website_url":          offer.WebsiteURL,
		"primary_category":     offer.PrimaryCategory,
		"keywords":             offer.Keywords,
		"tags":                 offer.Tags,
		"commission_type":      offer.CommissionType,
		"commission_value":     offer.CommissionValue,
		"commission_currency":  offer.CommissionCurrency,
		"cookie_duration_days": offer.CookieDurationDays,
		"refund_window_days":   offer.RefundWindowDays,
		"terms":                offer.Terms,
		"maker_name":           offer.MakerName,
		"product":              publicOfferProductJSON(offer),
	}
	for k, v := range listingFields(offer) {
		item[k] = v
	}
	if history := offer.PlacementHistory; history != nil && history.VerifiedPlacements90d > 0 {
		item["placement_history"] = history
	}
	return item
}

func publicOfferProductJSON(offer database.MarketplaceOffer) gin.H {
	kind, amount := offer.PricingKind, offer.PricingAmountMinor
	if kind == "" {
		kind, amount = "unknown", nil
	}
	source := offer.PricingSourceURL
	if source == "" {
		source = offer.PricingURL
	}
	optional := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return gin.H{
		"summary":         offer.BuyerSummary,
		"audience_tags":   offer.AudienceTags,
		"product_url":     offer.WebsiteURL,
		"buyer_terms_url": optional(offer.BuyerTermsURL),
		"pricing": gin.H{
			"kind": kind, "amount_minor": amount, "currency": optional(offer.PricingCurrency),
			"billing_period": optional(offer.PricingBillingPeriod), "source_url": optional(source),
			"checked_at": offer.PricingCheckedAt,
		},
	}
}

// PublicOffer is GET /v1/offers/:id — one listed offer for the offer page.
func (h *AgentEntry) PublicOffer(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !validOfferID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That offer is not listed."})
		return
	}
	offer, err := h.DB.GetPublicOffer(c.Request.Context(), id)
	if errors.Is(err, database.ErrOfferNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That offer is not listed."})
		return
	}
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, gin.H{"offer": publicOfferJSON(offer)})
}
