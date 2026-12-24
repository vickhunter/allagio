package a2ui

import "fmt"

func surface(template, id string, data map[string]any, children ...Component) (Surface, error) {
	s := Surface{Version: Version, MimeType: MimeType, Template: template, SurfaceID: id, DataModel: data,
		Root: Component{Type: "Card", Children: []Component{{Type: "Column", Children: children}}}}
	if err := ValidateSurface(s); err != nil {
		return Surface{}, err
	}
	return s, nil
}

func text(value string) Component {
	return Component{Type: "Text", Props: map[string]string{"text": value}}
}

func badge(value string) Component {
	return Component{Type: "Badge", Props: map[string]string{"text": value}}
}

func button(label, target string) Component {
	return Component{Type: "Button", Props: map[string]string{"label": label}, Action: &Action{Type: "open_url", URL: target}}
}

func verified(count int) string {
	return fmt.Sprintf("Verified placements in 90 days: %d", count)
}

type OwnerApproval struct {
	PlacementID, OfferTitle, MakerName, PlacementCopy, MaxLiability, OwnerApprovalURL string
	VerifiedPlacements90d                                                             int
	TestMode                                                                          bool
}

func (a OwnerApproval) Surface() (Surface, error) {
	data := map[string]any{
		"offer_title": a.OfferTitle, "maker_name": a.MakerName, "disclosure_label": "Sponsored", "placement_copy": a.PlacementCopy,
		"max_liability": a.MaxLiability, "verified_placements_90d": a.VerifiedPlacements90d, "owner_approval_url": a.OwnerApprovalURL,
	}
	nodes := []Component{badge("Sponsored"), text(a.OfferTitle), text(a.MakerName), text(a.PlacementCopy),
		{Type: "Divider"}, text("Maximum liability: " + a.MaxLiability), text(verified(a.VerifiedPlacements90d))}
	if a.TestMode {
		const notice = "Test mode — no real money moves"
		data["test_mode_notice"] = notice
		nodes = append(nodes, text(notice))
	}
	nodes = append(nodes, Component{Type: "Row", Children: []Component{button("Approve", a.OwnerApprovalURL), button("Decline", a.OwnerApprovalURL)}})
	return surface(TemplateOwnerApproval, "owner-approval:"+a.PlacementID, data, nodes...)
}

type SponsoredPlacement struct {
	PlacementID, OfferID, Headline, Summary, TrackedURL string
	VerifiedPlacements90d                               int
}

func (p SponsoredPlacement) Surface() (Surface, error) {
	const cta = "Learn more"
	data := map[string]any{
		"disclosure_label": "Sponsored", "headline": p.Headline, "summary": p.Summary, "cta_label": cta,
		"tracked_url": p.TrackedURL, "offer_id": p.OfferID, "placement_id": p.PlacementID,
	}
	nodes := []Component{badge("Sponsored"), text(p.Headline), text(p.Summary)}
	if p.VerifiedPlacements90d > 0 {
		label := verified(p.VerifiedPlacements90d)
		data["verified_badge"] = label
		nodes = append(nodes, badge(label))
	}
	nodes = append(nodes, button(cta, p.TrackedURL))
	return surface(TemplateSponsoredPlacement, "sponsored-placement:"+p.PlacementID, data, nodes...)
}

type OfferCard struct {
	OfferID, OfferTitle, Category, CommissionTerms, BudgetAudienceFit string
	VerifiedPlacements90d                                             int
}

func (o OfferCard) Surface() (Surface, error) {
	data := map[string]any{
		"offer_id": o.OfferID, "offer_title": o.OfferTitle, "category": o.Category, "commission_terms": o.CommissionTerms,
		"budget_audience_fit": o.BudgetAudienceFit, "verified_placements_90d": o.VerifiedPlacements90d,
	}
	return surface(TemplateOfferCard, "offer-card:"+o.OfferID, data,
		text(o.OfferTitle), text(o.Category), text(o.CommissionTerms), text(o.BudgetAudienceFit), text(verified(o.VerifiedPlacements90d)), text("Offer ID: "+o.OfferID))
}
