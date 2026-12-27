package handlers

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	defaultExtraDays = 7
	maxExtraDays     = 30
)

var (
	currencyCode   = regexp.MustCompile(`^[A-Z]{3}$`)
	errTradeAction = errors.New("trade action")
)

type tradeView struct {
	ID        string        `json:"id"`
	OwnerID   string        `json:"owner_id"`
	Title     string        `json:"title"`
	State     string        `json:"state"`
	TermsHash string        `json:"terms_hash"`
	Label     string        `json:"label"`
	StartedAt *time.Time    `json:"started_at"`
	EndedAt   *time.Time    `json:"ended_at"`
	You       tradeSideView `json:"you"`
	Partner   tradeSideView `json:"partner"`
	Actions   []string      `json:"actions"`
}

type tradeSideView struct {
	Party      string               `json:"party"`
	Name       string               `json:"name"`
	Gives      string               `json:"gives"`
	Missing    string               `json:"missing,omitempty"`
	PausedAt   *time.Time           `json:"paused_at"`
	Value      *orp.Money           `json:"value"`
	Placements []tradePlacementView `json:"placements"`
}

type tradePlacementView struct {
	Obligation string     `json:"obligation"`
	Title      string     `json:"title"`
	Text       string     `json:"text"`
	URL        string     `json:"url"`
	State      string     `json:"state"`
	DueAt      time.Time  `json:"due_at"`
	StartedAt  *time.Time `json:"started_at"`
	EndsAt     *time.Time `json:"ends_at"`
	SeenAt     *time.Time `json:"seen_at"`
	ProofURL   string     `json:"proof_url,omitempty"`
	Opens      int        `json:"opens"`
}

func (h *HostedHandler) mountTrades(api *gin.RouterGroup) {
	api.GET("/trades", h.listTrades)
	api.GET("/trades/:id", h.forTrade(h.getTrade))
	api.POST("/trades/:id/pause", h.forTrade(h.tradeAction("pause")))
	api.POST("/trades/:id/resume", h.forTrade(h.tradeAction("resume")))
	api.POST("/trades/:id/extend", h.forTrade(h.tradeAction("extend")))
	api.POST("/trades/:id/end", h.forTrade(h.tradeAction("end")))
	api.PUT("/trades/:id/value", h.forTrade(h.putTradeValue))
	api.GET("/slots", h.listSlots)
	api.PUT("/slots/:id", h.putSlot)
}

func (w *tradeWork) viewState(waiting bool) string {
	switch {
	case waiting:
		return "waiting"
	case !w.running():
		return "ended"
	case w.paused(w.deal.OffererOwner) || w.paused(w.deal.AcceptorOwner):
		return "paused"
	case w.missing(w.deal.OffererOwner) != "" || w.missing(w.deal.AcceptorOwner) != "":
		return "missing"
	case w.deal.State == "disputed":
		return "disputed"
	}
	return "running"
}

func (h *ORPHost) sideView(ctx context.Context, w *tradeWork, terms map[string]any, ownerID string) (tradeSideView, error) {
	side := w.trade.Side(ownerID)
	view := tradeSideView{Party: w.party(ownerID), Gives: "mention", Missing: w.missing(ownerID), PausedAt: side.PausedAt, Placements: []tradePlacementView{}}
	if w.givesSlot(ownerID) {
		view.Gives = "slot"
	}
	if side.ValueMinor != nil && side.Currency != nil {
		view.Value = &orp.Money{AmountMinor: *side.ValueMinor, Currency: *side.Currency}
	}
	clicks, err := orp.DecodeMany(w.deal.Tracking)
	if err != nil {
		clicks = orp.Many{}
	}
	for i, p := range w.trade.Placements {
		if p.OwnerID != ownerID {
			continue
		}
		place, row := placeOf(terms, p.Obligation), w.row(p.Obligation)
		item := tradePlacementView{
			Obligation: p.Obligation, Title: place.Title, Text: place.Text, URL: place.Destination,
			State: w.state(i), DueAt: w.dueAt(i), EndsAt: w.endsAt(i), SeenAt: p.SeenAt, ProofURL: str(row["url"]), Opens: int(p.Opens),
		}
		if at, err := time.Parse(time.RFC3339, str(row["verified_at"])); err == nil {
			item.StartedAt = &at
			if p.Card != "" && p.EndsAt != nil {
				start := p.EndsAt.Add(-p.Keep)
				item.StartedAt = &start
			}
		}
		if p.Card == "" {
			item.SeenAt = item.StartedAt
			item.Opens, _ = orp.ClickReadout(clicks, p.Obligation)
		}
		view.Placements = append(view.Placements, item)
		if view.Name == "" {
			spaces, err := h.Entry.DB.AllORPSpacesByOwner(ctx, ownerID)
			if err != nil {
				return view, err
			}
			for _, space := range spaces {
				if space.ID == place.SpaceID {
					view.Name = titleOf(space.Space)
				}
			}
		}
	}
	return view, nil
}

// viewTrade is one owner's side of a trade, or nil when the deal is not a
// trade of theirs.
func (h *ORPHost) viewTrade(ctx context.Context, dealID, ownerID string) (*tradeView, error) {
	deal, found, err := h.Entry.DB.GetORPDeal(ctx, dealID)
	if err != nil || !found {
		return nil, err
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return nil, err
	}
	trade, err := h.Entry.DB.GetTrade(ctx, deal.ID)
	if err != nil {
		return nil, err
	}
	waiting := trade == nil
	if waiting {
		if deal.State != "proposed" && deal.State != "awaiting" {
			return nil, nil
		}
		if trade, _, err = h.planTrade(ctx, deal, terms, h.now()); err != nil || trade == nil {
			return nil, err
		}
	}
	if trade.Side(ownerID) == nil {
		return nil, nil
	}
	w, err := newTradeWork(&deal, trade, h.now())
	if err != nil {
		return nil, err
	}
	view := &tradeView{
		ID: deal.ID, OwnerID: ownerID, Title: orp.TermsTitle(terms), State: w.viewState(waiting), TermsHash: deal.TermsHash, Label: orp.SlotLabel(terms),
		EndedAt: trade.EndedAt, Actions: []string{},
	}
	if !waiting {
		view.StartedAt, view.Actions = &trade.StartedAt, w.actions(ownerID)
		if view.State == "ended" && view.EndedAt == nil {
			view.EndedAt = &deal.UpdatedAt
		}
	}
	if view.You, err = h.sideView(ctx, w, terms, ownerID); err != nil {
		return nil, err
	}
	view.Partner, err = h.sideView(ctx, w, terms, w.partner(ownerID))
	view.Partner.Value = nil
	return view, err
}

func (h *HostedHandler) listTrades(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	trades := []*tradeView{}
	for _, member := range members {
		if trades, err = h.memberTrades(c.Request.Context(), member.ID, trades); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"trades": trades})
}

func (h *HostedHandler) memberTrades(ctx context.Context, ownerID string, trades []*tradeView) ([]*tradeView, error) {
	ids, err := h.DB.ListTradeDeals(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		view, err := h.Deals.viewTrade(ctx, id, ownerID)
		if err != nil {
			return nil, err
		}
		if view != nil {
			trades = append(trades, view)
		}
	}
	return trades, nil
}

// forTrade acts for the owner row of the account that sits on the trade.
func (h *HostedHandler) forTrade(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		deal, found, err := h.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		if h.actForMember(c, func(ownerID string) (bool, error) { return found && dealHasOwner(deal, ownerID), nil }) {
			next(c)
		}
	}
}

func (h *HostedHandler) getTrade(c *gin.Context) {
	view, err := h.Deals.viewTrade(c.Request.Context(), c.Param("id"), ownerFrom(c).ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if view == nil {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *HostedHandler) tradeAction(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		body := struct {
			Days int `json:"days"`
		}{Days: defaultExtraDays}
		if action == "extend" && c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&body); err != nil || body.Days < 1 || body.Days > maxExtraDays {
				c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "field": "days", "message": "Give from 1 to 30 days."})
				return
			}
		}
		ownerID, now := ownerFrom(c).ID, h.Deals.now()
		_, dns := h.Deals.origin(c)
		var d *disputeWork
		err := h.DB.ChangeTrade(c.Request.Context(), c.Param("id"), func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
			if trade.Side(ownerID) == nil {
				return nil, database.ErrORPState
			}
			w, err := newTradeWork(deal, trade, now)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(w.actions(ownerID), action) {
				return nil, errTradeAction
			}
			if d, err = w.disputeWork(dns); err != nil {
				return nil, err
			}
			switch action {
			case "pause":
				w.pause(ownerID)
			case "resume":
				w.resume(ownerID)
			case "extend":
				w.extend(d, ownerID, body.Days)
			case "end":
				w.stop(d)
			}
			w.keep(d)
			if err := w.save(); err != nil {
				return nil, err
			}
			return append(d.inbox, causedBy(h.Deals.dealInbox(dns, "", *deal, now), orp.MemberParty(dns, ownerID), nil)...), nil
		})
		switch {
		case errors.Is(err, database.ErrORPState):
			c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
		case errors.Is(err, errTradeAction):
			c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "This trade does not allow that now."})
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		default:
			h.Deals.spread(d, h.Deals.notifyOwner)
			h.getTrade(c)
		}
	}
}

func (h *HostedHandler) putTradeValue(c *gin.Context) {
	var body struct {
		AmountMinor *int64 `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.AmountMinor == nil || *body.AmountMinor < 0 || !currencyCode.MatchString(body.Currency) {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "message": "Give amount_minor and a three-letter currency."})
		return
	}
	saved, err := h.DB.SetTradeValue(c.Request.Context(), c.Param("id"), ownerFrom(c).ID, *body.AmountMinor, body.Currency)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !saved {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
		return
	}
	h.getTrade(c)
}

func (h *HostedHandler) listSlots(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	items := []slotItem{}
	for _, member := range members {
		slots, err := h.Deals.slotItems(c, member.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		for _, slot := range slots {
			slot.OwnerID = member.ID
			items = append(items, slot)
		}
	}
	c.JSON(http.StatusOK, gin.H{"slots": items})
}

func (h *HostedHandler) putSlot(c *gin.Context) {
	var body struct {
		Empty *bool `json:"empty"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Empty == nil {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "field": "empty"})
		return
	}
	if h.actForMember(c, func(ownerID string) (bool, error) {
		return h.DB.SetSlotEmpty(c.Request.Context(), ownerID, c.Param("id"), *body.Empty, h.Deals.now())
	}) {
		h.listSlots(c)
	}
}
