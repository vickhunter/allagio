package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"affilio-api/internal/a2ui"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/currency"
)

func verifiedCount(history *database.PlacementHistory) int {
	if history == nil {
		return 0
	}
	return history.VerifiedPlacements90d
}

func offerPrice(minor int64, code string) string {
	unit, err := currency.ParseISO(code)
	if err != nil || unit == (currency.Unit{}) {
		return fmt.Sprintf("%d minor units %s", minor, code)
	}
	scale, _ := currency.Standard.Rounding(unit)
	// Product pricing is non-negative. Insert the decimal point without
	// rounding large integer amounts through float64.
	amount := fmt.Sprintf("%0*d", scale+1, minor)
	if scale > 0 {
		point := len(amount) - scale
		amount = amount[:point] + "." + amount[point:]
	}
	return amount + " " + code
}

func offerSurfaces(offers []database.MarketplaceOffer) []a2ui.Surface {
	cards := make([]a2ui.Surface, 0, len(offers))
	for _, o := range offers {
		category := o.Category
		if category == "" {
			category = o.PrimaryCategory
		}
		commission := o.CommissionText
		if commission == "" {
			commission = offerCommissionLine(o)
		}
		if commission == "" {
			commission = "Commission not specified"
		}
		fit := o.PricingKind
		if fit == "" || fit == "unknown" {
			fit = "Price not specified"
		}
		if o.PricingAmountMinor != nil && o.PricingKind != "free" {
			fit += " " + offerPrice(*o.PricingAmountMinor, o.PricingCurrency)
			if o.PricingBillingPeriod != "" {
				fit += " " + o.PricingBillingPeriod
			}
		}
		if len(o.AudienceTags) > 0 {
			fit += " · " + strings.Join(o.AudienceTags, ", ")
		}
		card, err := (a2ui.OfferCard{
			OfferID: o.OfferID, OfferTitle: o.ProductName, Category: category, CommissionTerms: commission,
			BudgetAudienceFit: strings.TrimSpace(fit), VerifiedPlacements90d: verifiedCount(o.PlacementHistory),
		}).Surface()
		if err == nil {
			cards = append(cards, card)
		}
	}
	return cards
}

func (h *PlacementsHandler) opportunitySurfaces(ctx context.Context, items []opportunity) []a2ui.Surface {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.OfferID)
	}
	histories, err := h.DB.PublicPlacementHistory(ctx, ids, nil, h.now())
	if err != nil {
		return []a2ui.Surface{}
	}
	offers := make([]database.MarketplaceOffer, 0, len(items))
	for _, item := range items {
		o := *item.offer
		o.PlacementHistory = histories[o.OfferID]
		offers = append(offers, o)
	}
	return offerSurfaces(offers)
}

// A failed optional projection must not turn a persisted proposal into a
// retryable failure. Keep the owner link even when the card is unsafe.
func (h *PlacementsHandler) addPreparationSurface(ctx context.Context, body gin.H, p *database.Placement) {
	var review string
	if h.BaseURL != "" {
		review = h.BaseURL + "/owner/placements/" + p.ID
		body["owner_approval_url"] = review
	}
	if p.Status == "committed" {
		addSponsoredSurface(ctx, h.DB, body, p)
		return
	}
	if review == "" || p.Status != "pending" {
		return
	}
	offer, err := h.DB.GetPublicOffer(ctx, p.OfferID)
	if err != nil {
		return
	}
	var terms map[string]any
	if json.Unmarshal(p.Terms, &terms) != nil {
		return
	}
	// Native flat and percentage commissions are per conversion with no
	// volume cap. A single checkout amount is not a maximum for the deal.
	if _, ok := terms["obligations"]; !ok {
		terms["obligations"] = []any{map[string]any{"id": "commission", "action": "pay", "per": "conversion"}}
	}
	liability := orp.ComputeLiability(terms)
	maximum := "Unbounded"
	if money := liability.MaxLiability; money != nil {
		maximum = fmt.Sprintf("%d minor units (%s)", money.AmountMinor, money.Currency)
	} else if liability.Bounded {
		maximum = "No single currency maximum"
	}
	card, err := (a2ui.OwnerApproval{
		PlacementID: p.ID, OwnerApprovalURL: review, OfferTitle: offer.ProductName, MakerName: offer.MakerName,
		PlacementCopy: p.Copy, MaxLiability: maximum, TestMode: terms["payment_mode"] != "live",
		VerifiedPlacements90d: verifiedCount(offer.PlacementHistory),
	}).Surface()
	if err == nil {
		body["a2ui_surface"] = card
	}
}

// Bulk-load display facts for the WordPress inbox. Only the approved copy
// and its tracked link can cross from a receipt into a surface.
func sponsoredSurfaces(ctx context.Context, db *database.DB, items []database.Placement) map[string]*a2ui.Surface {
	ids := make([]string, 0, len(items))
	for _, p := range items {
		if p.Status == "committed" && p.RemovedAt == nil {
			ids = append(ids, p.OfferID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := db.PlacementOfferNames(ctx, ids)
	if err != nil {
		return nil
	}
	histories, err := db.PublicPlacementHistory(ctx, ids, nil, time.Now())
	if err != nil {
		return nil
	}
	cards := make(map[string]*a2ui.Surface)
	for _, p := range items {
		if p.Status != "committed" || p.RemovedAt != nil {
			continue
		}
		var receipt struct {
			TrackedLink  string `json:"tracked_link"`
			ApprovedText string `json:"approved_text"`
		}
		if json.Unmarshal(p.Receipt, &receipt) != nil || receipt.TrackedLink == "" {
			continue
		}
		if receipt.ApprovedText == "" {
			receipt.ApprovedText = p.Copy
		}
		card, err := (a2ui.SponsoredPlacement{
			PlacementID: p.ID, OfferID: p.OfferID, Headline: names[p.OfferID], Summary: receipt.ApprovedText,
			TrackedURL: receipt.TrackedLink, VerifiedPlacements90d: verifiedCount(histories[p.OfferID]),
		}).Surface()
		if err == nil {
			cards[p.ID] = &card
		}
	}
	return cards
}

func addSponsoredSurface(ctx context.Context, db *database.DB, body gin.H, p *database.Placement) {
	if card := sponsoredSurfaces(ctx, db, []database.Placement{*p})[p.ID]; card != nil {
		body["a2ui_surface"] = card
	}
}
