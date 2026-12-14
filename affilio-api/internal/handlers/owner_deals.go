package handlers

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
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
	Tracking         []ownerDealTrack       `json:"tracking,omitempty"`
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

type ownerDealDetail struct {
	ownerDeal
	Conversions      int64            `json:"conversions"`
	Earned           *ownerDealMoney  `json:"earned"`
	EarnedByCurrency []ownerDealMoney `json:"earned_by_currency,omitempty"`
}

type ownerDealMoney struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

func (view ownerDealDetail) earnedAmounts() []ownerDealMoney {
	if view.Earned != nil {
		return []ownerDealMoney{*view.Earned}
	}
	return view.EarnedByCurrency
}

type ownerDealParty struct {
	ID    string         `json:"id"`
	Role  string         `json:"role,omitempty"`
	You   bool           `json:"you"`
	Name  string         `json:"name,omitempty"`
	Terms map[string]any `json:"terms,omitempty"`
}

// ownerDealTrack is the tracked link already stored on the deal.
// The link is the public /go URL. The token itself stays in storage.
type ownerDealTrack struct {
	Link    string            `json:"link,omitempty"`
	Status  string            `json:"status,omitempty"`
	Clicks  int               `json:"clicks,omitempty"`
	Receipt *ownerDealReceipt `json:"receipt,omitempty"`
}

type ownerDealReceipt struct {
	ID         string `json:"id"`
	Method     string `json:"method,omitempty"`
	VerifiedAt string `json:"verified_at,omitempty"`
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
// plus outcomes and the message timeline this owner's inbox recorded for it.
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
	view, err := h.ownerDealDetailView(ctx, deal, o.ID, dns, origin)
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
	c.JSON(200, gin.H{"deal": view, "events": events})
}

// OwnerDealPage is the signed-in human page for one deal.
// A deal this owner does not sit on is 404, same as the JSON read.
// Payout and outcomes come from the same view as GET /owner/api/deals/:id.
func (h *HostedHandler) OwnerDealPage(c *gin.Context) {
	o := ownerFrom(c)
	ctx := c.Request.Context()
	deal, found, err := h.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.Status(500)
		return
	}
	if !found || !dealHasOwner(deal, o.ID) {
		c.Data(404, "text/html; charset=utf-8", []byte(humanDealMissing()))
		return
	}
	origin, dns := (&ORPHost{Entry: &AgentEntry{BaseURL: h.BaseURL}}).origin(c)
	view, err := h.ownerDealDetailView(ctx, deal, o.ID, dns, origin)
	if err != nil {
		c.Status(500)
		return
	}
	if err := h.composeOwnerDealPage(c, &view.ownerDeal, deal, origin); err != nil {
		c.Status(500)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex")
	c.Data(200, "text/html; charset=utf-8", []byte(humanDealPage(view, deal.Obligations)))
}

func (h *HostedHandler) ownerDealDetailView(ctx context.Context, deal database.ORPDeal, ownerID, dns, origin string) (ownerDealDetail, error) {
	payouts, err := h.DB.LatestORPPayoutsByDeal(ctx, []string{deal.ID})
	if err != nil {
		return ownerDealDetail{}, err
	}
	conversions, totals, err := h.DB.ORPOutcomeSummary(ctx, deal.ID)
	if err != nil {
		return ownerDealDetail{}, err
	}
	view := ownerDealDetail{ownerDeal: ownerDealView(deal, ownerID, dns, origin), Conversions: conversions}
	view.Payout = ownerPayoutView(deal, payouts[deal.ID])
	if terms, err := decodeObject(deal.Terms); err == nil {
		view.Terms = terms
	}
	for _, total := range totals {
		money := ownerDealMoney{AmountMinor: total.EarnedMinor, Currency: total.Currency}
		if len(totals) == 1 {
			view.Earned = &money
		} else {
			view.EarnedByCurrency = append(view.EarnedByCurrency, money)
		}
	}
	return view, nil
}

// OwnerOnboarding sends a signed-in owner back to the home.
// The page is a redirect, not a second setup form.
func (h *HostedHandler) OwnerOnboarding(c *gin.Context) {
	c.Redirect(302, "/owner")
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

// composeOwnerDealPage fills names and the tracked link from rows that already
// exist. It does not change payout, which stays the D-214 summary.
func (h *HostedHandler) composeOwnerDealPage(c *gin.Context, view *ownerDeal, deal database.ORPDeal, origin string) error {
	names := map[string]string{}
	for _, id := range dealOwnerIDs(deal) {
		name, err := h.DB.OwnerApprovalName(c.Request.Context(), id)
		if err != nil {
			return err
		}
		names[id] = name
	}
	applyPartyDetail(view, deal, names)
	view.Tracking = ownerTracks(deal, origin)
	return nil
}

func dealOwnerIDs(deal database.ORPDeal) []string {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	add(deal.OffererOwner)
	add(deal.AcceptorOwner)
	if doc, err := orp.DecodeMany(deal.Parties); err == nil {
		for _, seat := range doc.Seats {
			add(seat.Owner)
		}
	}
	return ids
}

func applyPartyDetail(view *ownerDeal, deal database.ORPDeal, names map[string]string) {
	doc, err := orp.DecodeMany(deal.Parties)
	if err == nil && len(doc.Seats) > 0 && len(doc.Seats) == len(view.Parties) {
		for i, seat := range doc.Seats {
			view.Parties[i].Name = names[seat.Owner]
			if len(seat.Terms) > 0 {
				view.Parties[i].Terms = seat.Terms
			}
		}
		return
	}
	you := ownerDealParty{Role: "acceptor", You: true, Name: names[deal.AcceptorOwner]}
	other := ownerDealParty{ID: deal.OffererParty, Role: "offerer", Name: names[deal.OffererOwner]}
	if view.Role == "offerer" {
		you = ownerDealParty{Role: "offerer", You: true, Name: names[deal.OffererOwner]}
		other = ownerDealParty{ID: deal.AcceptorParty, Role: "acceptor", Name: names[deal.AcceptorOwner]}
	}
	if len(view.Parties) == 0 && (you.Name != "" || other.Name != "" || other.ID != "") {
		view.Parties = []ownerDealParty{you, other}
	}
}

func ownerTracks(deal database.ORPDeal, origin string) []ownerDealTrack {
	doc, err := orp.DecodeMany(deal.Parties)
	if err != nil || len(doc.Tracking) == 0 {
		if len(deal.Tracking) == 0 || string(deal.Tracking) == "null" {
			return nil
		}
		if json.Unmarshal(deal.Tracking, &doc) != nil || len(doc.Tracking) == 0 {
			return nil
		}
	}
	out := make([]ownerDealTrack, 0, len(doc.Tracking))
	for _, entry := range doc.Tracking {
		if entry.Token == "" {
			continue
		}
		clicks, _ := orp.ClickReadout(doc, entry.Obligation)
		row := ownerDealTrack{
			Link:   strings.TrimRight(origin, "/") + "/go/" + entry.Token,
			Status: entry.Status,
			Clicks: clicks,
		}
		for _, receipt := range doc.LinkReceipts {
			if receipt.Obligation != entry.Obligation || receipt.ID == "" {
				continue
			}
			method := receipt.Method
			if method == "" {
				method = "link"
			}
			row.Receipt = &ownerDealReceipt{ID: receipt.ID, Method: method, VerifiedAt: receipt.VerifiedAt}
			break
		}
		out = append(out, row)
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
