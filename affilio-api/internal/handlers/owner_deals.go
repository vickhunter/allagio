package handlers

import (
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

// ownerDeal is the workspace view of one ORP deal. It carries no terms body:
// the approval page shows terms before an owner decides.
type ownerDeal struct {
	ID               string                 `json:"id"`
	State            string                 `json:"state"`
	Role             string                 `json:"role"`
	Title            string                 `json:"title"`
	Kind             string                 `json:"kind"`
	Disclosure       string                 `json:"disclosure,omitempty"`
	Counterparty     string                 `json:"counterparty,omitempty"`
	Parties          []ownerDealParty       `json:"parties,omitempty"`
	Terms            map[string]any         `json:"terms,omitempty"`
	Payout           ownerDealPayoutSummary `json:"payout"`
	WaitingOnYou     bool                   `json:"waiting_on_you"`
	WaitingStep      string                 `json:"waiting_step,omitempty"`
	ApproveURL       string                 `json:"approve_url,omitempty"`
	OwnerApprovalURL string                 `json:"owner_approval_url,omitempty"`
	UpdatedAt        time.Time              `json:"updated_at"`
	CreatedAt        time.Time              `json:"created_at"`
}

type ownerDealPayoutSummary struct {
	Mode  string `json:"mode"`
	State string `json:"state"`
}

type ownerDealParty struct {
	ID   string `json:"id"`
	Role string `json:"role,omitempty"`
	You  bool   `json:"you"`
}

// OwnerDeals lists the signed-in owner's ORP deals for the workspace inbox.
// An approve URL is only returned for a deal whose waiting party is this owner;
// the token stays out of JSON for every other deal.
func (h *HostedHandler) OwnerDeals(c *gin.Context) {
	o := ownerFrom(c)
	ctx := c.Request.Context()
	deals, err := h.DB.ListOwnerORPDeals(ctx, o.ID, 50)
	if err != nil {
		c.Status(500)
		return
	}
	origin, dns := (&ORPHost{Entry: &AgentEntry{BaseURL: h.BaseURL}}).origin(c)
	out := make([]ownerDeal, 0, len(deals))
	ids := make([]string, 0, len(deals))
	for _, deal := range deals {
		ids = append(ids, deal.ID)
	}
	payouts, err := h.DB.LatestORPPayoutsByDeal(ctx, ids)
	if err != nil {
		c.Status(500)
		return
	}
	for _, deal := range deals {
		view := ownerDealView(deal, o.ID, dns, origin)
		view.Payout = ownerPayoutView(deal, payouts[deal.ID])
		out = append(out, view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].WaitingOnYou && !out[j].WaitingOnYou
	})
	c.JSON(200, gin.H{"deals": out})
}

// OwnerDeal is the workspace detail for one deal: the same view as the list
// plus the message timeline this owner's inbox recorded for it.
// A deal the owner does not sit on answers 404, same as an unknown id.
func (h *HostedHandler) OwnerDeal(c *gin.Context) {
	o := ownerFrom(c)
	ctx := c.Request.Context()
	deal, found, err := h.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.Status(500)
		return
	}
	if !found || !dealHasOwner(deal, o.ID) {
		c.JSON(404, gin.H{"reason": "not_found"})
		return
	}
	origin, dns := (&ORPHost{Entry: &AgentEntry{BaseURL: h.BaseURL}}).origin(c)
	payouts, err := h.DB.LatestORPPayoutsByDeal(ctx, []string{deal.ID})
	if err != nil {
		c.Status(500)
		return
	}
	messages, err := h.DB.ListORPDealEvents(ctx, o.ID, deal.ID, 200)
	if err != nil {
		c.Status(500)
		return
	}
	events := make([]gin.H, 0, len(messages))
	for _, raw := range messages {
		doc, err := decodeObject(raw)
		if err != nil {
			continue
		}
		event := gin.H{
			"type": doc["type"],
			"from": doc["from"],
			"ts":   doc["ts"],
		}
		if body, ok := doc["body"].(map[string]any); ok {
			if link := addOwnerApprovalURL(doc, origin); link != "" {
				event["owner_approval_url"] = link
			}
			if state, _ := body["state"].(string); state != "" {
				event["state"] = state
			}
		}
		events = append(events, event)
	}
	view := ownerDealView(deal, o.ID, dns, origin)
	view.Payout = ownerPayoutView(deal, payouts[deal.ID])
	if terms, err := decodeObject(deal.Terms); err == nil {
		view.Terms = terms
	}
	c.JSON(200, gin.H{"deal": view, "events": events})
}

func ownerPayoutView(deal database.ORPDeal, payout database.ORPPayoutStatus) ownerDealPayoutSummary {
	out := ownerDealPayoutSummary{Mode: "test", State: "none"}
	if payout.Mode == "" {
		return out
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return out
	}
	obligations, _ := terms["obligations"].([]any)
	for _, raw := range obligations {
		obligation, _ := raw.(map[string]any)
		if obligation["action"] != "pay" {
			continue
		}
		out.Mode = payout.Mode
		if payout.State != "paid" {
			out.State = "pending"
		} else if payout.Mode == "test" {
			out.State = "paid_test"
		}
		break
	}
	return out
}

// dealHasOwner reports whether the owner sits on this deal —
// as offerer or acceptor on 0.3, or holding a parties seat on 0.4.
func dealHasOwner(deal database.ORPDeal, ownerID string) bool {
	if len(deal.Parties) != 0 && string(deal.Parties) != "null" {
		if doc, err := decodeObject(deal.Parties); err == nil {
			if seats, _ := doc["seats"].([]any); len(seats) > 0 {
				for _, raw := range seats {
					seat, _ := raw.(map[string]any)
					if owner, _ := seat["owner"].(string); owner == ownerID {
						return true
					}
				}
				return false
			}
		}
	}
	return deal.OffererOwner == ownerID || deal.AcceptorOwner == ownerID
}

func ownerDealView(deal database.ORPDeal, ownerID, dns string, origin ...string) ownerDeal {
	view := ownerDeal{ID: deal.ID, State: deal.State, UpdatedAt: deal.UpdatedAt, CreatedAt: deal.CreatedAt}
	if terms, err := decodeObject(deal.Terms); err == nil && terms != nil {
		view.Title = orp.TermsTitle(terms)
		view.Disclosure = orp.DisclosureLabel(terms)
		if kind, _ := terms["kind"].(string); kind != "" {
			view.Kind = kind
		}
	}
	if len(deal.Parties) != 0 && string(deal.Parties) != "null" {
		if doc, err := decodeObject(deal.Parties); err == nil {
			seats, _ := doc["seats"].([]any)
			for _, raw := range seats {
				seat, _ := raw.(map[string]any)
				party := ownerDealParty{}
				party.ID, _ = seat["id"].(string)
				party.Role, _ = seat["role"].(string)
				seatOwner, _ := seat["owner"].(string)
				party.You = seatOwner == ownerID
				view.Parties = append(view.Parties, party)
			}
		}
		view.Role = "party"
		for _, party := range view.Parties {
			if party.You {
				view.Role = party.Role
			}
		}
	} else {
		if deal.OffererOwner == ownerID {
			view.Role = "offerer"
			view.Counterparty = deal.AcceptorParty
		} else {
			view.Role = "acceptor"
			view.Counterparty = deal.OffererParty
		}
	}
	if waiting, err := decodeObject(deal.Waiting); err == nil && waiting != nil {
		step, _ := waiting["step"].(string)
		party, _ := waiting["party"].(string)
		if waitingOwner, ok := orp.OwnerFromParty(dns, party); ok && waitingOwner == ownerID {
			view.WaitingOnYou = true
			view.WaitingStep = step
			if escalation, _ := waiting["escalation"].(string); escalation != "" {
				view.ApproveURL = orp.ApproveURL("", escalation)
				if len(origin) > 0 {
					view.OwnerApprovalURL = orp.OwnerApproveURL(origin[0], escalation)
				}
			}
		}
	}
	return view
}
