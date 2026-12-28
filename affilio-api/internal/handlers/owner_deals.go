package handlers

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

// ownerDeal is the workspace view of one ORP deal. Only the detail read
// carries the terms, their hash and the state of each obligation.
type ownerDeal struct {
	ID           string           `json:"id"`
	OwnerID      string           `json:"owner_id"`
	State        string           `json:"state"`
	Role         string           `json:"role"`
	Title        string           `json:"title"`
	Kind         string           `json:"kind"`
	Disclosure   string           `json:"disclosure,omitempty"`
	Counterparty string           `json:"counterparty,omitempty"`
	Parties      []ownerDealParty `json:"parties,omitempty"`
	Side         string           `json:"side,omitempty"`
	Pay          map[string]any   `json:"pay,omitempty"`
	Terms        map[string]any   `json:"terms,omitempty"`
	TermsHash    string           `json:"terms_hash,omitempty"`
	Obligations  []map[string]any `json:"obligations,omitempty"`
	Payouts      []ownerPayout    `json:"payouts,omitempty"`
	WaitingOnYou bool             `json:"waiting_on_you"`
	// YourTurn says that the owner can say yes or no to these terms now.
	YourTurn bool        `json:"your_turn"`
	Request  string      `json:"request,omitempty"`
	AnswerBy *time.Time  `json:"answer_by,omitempty"`
	Places   []dealPlace `json:"places,omitempty"`
	// Confirm lists reported work that only a counterparty can vouch for.
	Confirm  []ownerConfirmation `json:"confirm,omitempty"`
	Disputes []disputeView       `json:"disputes,omitempty"`
	Claims   map[string][]string `json:"claims,omitempty"`
	// PublicPage is set once the deal may have a public page (DL14).
	PublicPage  *dealPageNews `json:"public_page,omitempty"`
	WaitingStep string        `json:"waiting_step,omitempty"`
	ApproveURL  string        `json:"approve_url,omitempty"`
	UpdatedAt   time.Time     `json:"updated_at"`
	CreatedAt   time.Time     `json:"created_at"`
}

type ownerDealParty struct {
	ID   string `json:"id"`
	Role string `json:"role,omitempty"`
	You  bool   `json:"you"`
}

// OwnerDeals lists the ORP deals of every agent in the signed-in owner's
// account for the workspace inbox.
// An approve URL is only returned for a deal whose waiting party is this owner;
// the token stays out of JSON for every other deal.
func (h *HostedHandler) OwnerDeals(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.Status(500)
		return
	}
	dns := h.host()
	out := []ownerDeal{}
	for _, member := range members {
		deals, err := h.DB.ListOwnerORPDeals(c.Request.Context(), member.ID, 50)
		if err != nil {
			c.Status(500)
			return
		}
		for _, deal := range deals {
			view := ownerDealView(deal, member.ID, dns)
			view.Confirm = h.Deals.ownerConfirmations(deal, member.ID)
			if deal.State == "disputed" || leftUnsettled(deal) {
				if err := h.ownerDisputes(c.Request.Context(), &deal, &view); err != nil {
					c.Status(500)
					return
				}
			}
			out = append(out, view)
		}
	}
	slices.SortStableFunc(out, func(a, b ownerDeal) int {
		if a.WaitingOnYou != b.WaitingOnYou {
			if a.WaitingOnYou {
				return -1
			}
			return 1
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})
	c.JSON(200, gin.H{"deals": out})
}

// OwnerDeal is the workspace detail for one deal: the same view as the list
// plus the message timeline this owner's inbox recorded for it.
// A deal the owner does not sit on answers 404, same as an unknown id.
func (h *HostedHandler) OwnerDeal(c *gin.Context) {
	deal, found, err := h.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Status(500)
		return
	}
	if !h.actForMember(c, func(ownerID string) (bool, error) {
		return found && dealHasOwner(deal, ownerID) && openedFor(c, ownerID), nil
	}) {
		return
	}
	o := ownerFrom(c)
	messages, err := h.DB.ListORPDealEvents(c.Request.Context(), o.ID, deal.ID, 200)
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
			for _, key := range []string{"state", "result", "method", "action"} {
				if value, _ := body[key].(string); value != "" {
					event[key] = value
				}
			}
		}
		extensions, _ := doc["ext"].(map[string]any)
		if note := str(extensions[noteExtension]); note != "" {
			event["note"] = note
		}
		by := str(doc["from"])
		if by == orp.HostParty(h.host()) {
			by = str(extensions[byExtension])
		}
		if by != "" {
			event["by"] = by
		}
		events = append(events, event)
	}
	view := ownerDealView(deal, o.ID, h.host())
	if terms, err := decodeObject(deal.Terms); err == nil {
		view.Terms = terms
		view.TermsHash = deal.TermsHash
	}
	view.Request = deal.RequestID
	if deal.State == "proposed" {
		view.AnswerBy = answerBy(deal)
	}
	if view.Places, err = h.dealPlaces(c.Request.Context(), deal, o.ID); err != nil {
		c.Status(500)
		return
	}
	view.Obligations = ownerDealObligations(deal.Obligations, func(party string) bool { return h.Deals.ownerOf(deal, party) == o.ID })
	view.Confirm = h.Deals.ownerConfirmations(deal, o.ID)
	if err := h.ownerDisputes(c.Request.Context(), &deal, &view); err != nil {
		c.Status(500)
		return
	}
	if view.Payouts, err = h.ownerDealPayouts(c.Request.Context(), deal.ID, o.ID); err != nil {
		c.Status(500)
		return
	}
	if view.PublicPage, err = h.dealPageNews(c.Request.Context(), deal, o.ID); err != nil {
		c.Status(500)
		return
	}
	c.JSON(200, gin.H{"deal": view, "events": events})
}

// leftUnsettled reports whether a dispute ended without a result that the
// parties can still agree on.
func leftUnsettled(deal database.ORPDeal) bool {
	var rows []map[string]any
	if deal.State != "active" || json.Unmarshal(deal.Obligations, &rows) != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(row map[string]any) bool { return row["unsettled"] == true })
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

func ownerDealView(deal database.ORPDeal, ownerID, dns string) ownerDeal {
	view := ownerDeal{ID: deal.ID, OwnerID: ownerID, State: deal.State, UpdatedAt: deal.UpdatedAt, CreatedAt: deal.CreatedAt}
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
	if terms, err := decodeObject(deal.Terms); err == nil {
		view.Side, view.Pay = ownerDealPay(terms, ownerSeats(view))
	}
	if waiting, err := decodeObject(deal.Waiting); err == nil && waiting != nil {
		step, _ := waiting["step"].(string)
		party, _ := waiting["party"].(string)
		if waitingOwner, ok := orp.OwnerFromParty(dns, party); ok && waitingOwner == ownerID {
			view.WaitingOnYou = true
			view.WaitingStep = step
			if escalation, _ := waiting["escalation"].(string); escalation != "" {
				view.ApproveURL = "/orp/approve/" + escalation
			}
		}
	}
	view.YourTurn = canAccept(deal, orp.MemberParty(dns, ownerID))
	return view
}

// ownerSeats lists the names that terms use for this owner: the role on 0.3,
// the party id on 0.4.
func ownerSeats(view ownerDeal) []any {
	seats := []any{}
	for _, party := range view.Parties {
		if party.You {
			seats = append(seats, party.ID)
		}
	}
	if len(seats) == 0 {
		seats = append(seats, view.Role)
	}
	return seats
}

// ownerDealPay returns the first payment in the terms and which side of it the
// owner is on: the one who pays gets customers, the one who is paid is earning.
// A deal without a payment has no side.
func ownerDealPay(terms map[string]any, seats []any) (string, map[string]any) {
	obligations, _ := terms["obligations"].([]any)
	for _, raw := range obligations {
		obligation, _ := raw.(map[string]any)
		if obligation["action"] != "pay" {
			continue
		}
		pay := pickKeys(obligation, "per", "amount", "rate_bps", "cap")
		if slices.Contains(seats, obligation["by"]) {
			return "customers", pay
		}
		return "earning", pay
	}
	return "", nil
}

func ownerDealObligations(raw json.RawMessage, isYours func(party string) bool) []map[string]any {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		view := pickKeys(row, "id", "state", "method", "url", "verified_at", "test_fixture", "unsettled", "unread_since", "gone_since", "keep_until")
		if by, err := time.Parse(time.RFC3339, str(row["confirm_by"])); err == nil {
			view["reported_at"] = by.Add(-confirmWindow)
		}
		if row["method"] == "attestation" {
			view["answered_at"] = row["at"]
			view["answered_by_you"] = isYours(str(row["attester"]))
		}
		out = append(out, view)
	}
	return out
}

func pickKeys(from map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, key := range keys {
		if value, ok := from[key]; ok {
			out[key] = value
		}
	}
	return out
}
