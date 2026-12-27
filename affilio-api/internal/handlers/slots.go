package handlers

import (
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

//go:embed slot.js
var slotScript []byte

func mountSlots(h *ORPHost, r gin.IRouter) {
	r.GET("/slot.js", serveSlotScript)
	r.GET("/slots/:id", h.SlotCard)
	r.POST("/slots/:id/seen/:card", h.SlotSeen)
	r.GET("/slots/:id/open/:card", h.SlotOpen)
	r.GET("/orp/slots", h.AgentSlots)
}

func serveSlotScript(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/javascript; charset=utf-8", slotScript)
}

// slotWork loads the trade a slot shows now. It is nil for an empty slot.
func (h *ORPHost) slotWork(c *gin.Context, slotID string) (*tradeWork, error) {
	dealID, found, err := h.Entry.DB.TradeInSlot(c.Request.Context(), slotID)
	if err != nil || !found {
		return nil, err
	}
	return h.tradeWork(c, dealID)
}

func (h *ORPHost) tradeWork(c *gin.Context, dealID string) (*tradeWork, error) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), dealID)
	if err != nil || !found {
		return nil, err
	}
	trade, err := h.Entry.DB.GetTrade(c.Request.Context(), dealID)
	if err != nil || trade == nil {
		return nil, err
	}
	return newTradeWork(&deal, trade, h.now())
}

// atHome reports whether a browser asked from the address the owner gave the
// slot. An app without a web page sends no Origin.
func atHome(c *gin.Context, slot database.Slot) bool {
	origin := c.GetHeader("Origin")
	return origin == "" || onHost(origin, pageHost(slot.Space))
}

// SlotCard is what a slot shows now: 200 with one labelled card, or 204.
func (h *ORPHost) SlotCard(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.SlotLimiter.Allow(h.clientIP(c)) {
		c.Status(http.StatusTooManyRequests)
		return
	}
	slot, found, err := h.Entry.DB.GetSlot(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if !found {
		c.Status(http.StatusNotFound)
		return
	}
	if atHome(c, slot) {
		if err := h.Entry.DB.NoteSlotLoaded(c.Request.Context(), slot.ID, h.now()); err != nil {
			log.Printf("slot %s: %v", slot.ID, err)
		}
	}
	w, err := h.slotWork(c, slot.ID)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if w == nil || w.current() < 0 {
		c.Status(http.StatusNoContent)
		return
	}
	terms, err := decodeObject(w.deal.Terms)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	p := w.trade.Placements[w.current()]
	place := placeOf(terms, p.Obligation)
	origin, _ := h.origin(c)
	base := origin + "/slots/" + slot.ID
	c.JSON(http.StatusOK, gin.H{
		"label": orp.SlotLabel(terms), "title": place.Title, "text": place.Text,
		"url": base + "/open/" + p.Card, "seen_url": base + "/seen/" + p.Card,
	})
}

func placeOf(terms map[string]any, obligation string) orp.TradePlace {
	sides, _ := orp.TradePlaces(terms)
	for _, places := range sides {
		for _, place := range places {
			if place.Obligation == obligation {
				return place
			}
		}
	}
	return orp.TradePlace{}
}

// SlotSeen records that the card on show was on screen. It keeps the time and
// nothing about the visitor.
func (h *ORPHost) SlotSeen(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.SlotLimiter.Allow(h.clientIP(c)) {
		c.Status(http.StatusTooManyRequests)
		return
	}
	ctx, now := c.Request.Context(), h.now()
	slot, found, err := h.Entry.DB.GetSlot(ctx, c.Param("id"))
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if !found || !atHome(c, slot) {
		c.Status(http.StatusNoContent)
		return
	}
	w, err := h.slotWork(c, slot.ID)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if w == nil || !w.newlySeen(c.Param("card")) {
		c.Status(http.StatusNoContent)
		return
	}
	_, dns := h.origin(c)
	var d *disputeWork
	err = h.Entry.DB.ChangeTrade(ctx, w.deal.ID, func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
		locked, err := newTradeWork(deal, trade, now)
		if err != nil || !locked.newlySeen(c.Param("card")) {
			return nil, err
		}
		if d, err = locked.disputeWork(dns); err != nil {
			return nil, err
		}
		return locked.shown(d, dns, locked.current())
	})
	if err != nil {
		log.Printf("slot %s seen: %v", slot.ID, err)
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if d != nil {
		h.spread(d, h.notifyOwner)
	}
	c.Status(http.StatusNoContent)
}

// newlySeen is true for the card on show when it was not recorded this hour.
func (w *tradeWork) newlySeen(card string) bool {
	i := w.current()
	if i < 0 || w.trade.Placements[i].Card != card {
		return false
	}
	p := w.trade.Placements[i]
	unproved := w.deal.State != "awaiting" && w.row(p.Obligation)["state"] != "verified"
	return unproved || p.SeenAt == nil || p.SeenAt.Add(time.Hour).Before(w.now)
}

// SlotOpen sends a visitor to the partner's page. It counts people and adds
// no identifier to the address.
func (h *ORPHost) SlotOpen(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Robots-Tag", "noindex")
	origin, _ := h.origin(c)
	home := strings.TrimRight(origin, "/") + "/"
	purpose := c.GetHeader("Sec-Purpose") + " " + c.GetHeader("Purpose") + " " + c.GetHeader("X-Moz")
	human := orp.ClickClass(c.Request.Method, c.GetHeader("User-Agent"), purpose, c.Request.URL.RawQuery) == "human" && h.SlotLimiter.Allow(h.clientIP(c))
	dealID, obligation, err := h.Entry.DB.CountCardOpen(c.Request.Context(), c.Param("id"), c.Param("card"), human)
	if err != nil || dealID == "" {
		c.Redirect(http.StatusFound, home)
		return
	}
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), dealID)
	if err != nil || !found {
		c.Redirect(http.StatusFound, home)
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		c.Redirect(http.StatusFound, home)
		return
	}
	c.Redirect(http.StatusFound, placeOf(terms, obligation).Destination)
}

type slotItem struct {
	OwnerID  string       `json:"owner_id,omitempty"`
	ID       string       `json:"id"`
	SpaceID  string       `json:"space_id"`
	Name     string       `json:"name"`
	Listed   bool         `json:"listed"`
	Empty    bool         `json:"empty"`
	LoadedAt *time.Time   `json:"loaded_at"`
	Showing  *slotShowing `json:"showing"`
	Snippet  string       `json:"snippet"`
}

type slotShowing struct {
	DealID string `json:"deal_id"`
	Title  string `json:"title"`
}

func (h *ORPHost) slotItems(c *gin.Context, ownerID string) ([]slotItem, error) {
	slots, err := h.Entry.DB.ListSlots(c.Request.Context(), ownerID)
	if err != nil {
		return nil, err
	}
	origin, _ := h.origin(c)
	items := make([]slotItem, 0, len(slots))
	for _, slot := range slots {
		item := slotItem{
			ID: slot.ID, SpaceID: slot.SpaceID, Name: titleOf(slot.Space), Listed: slot.Listed, Empty: slot.EmptiedAt != nil, LoadedAt: slot.LoadedAt,
			Snippet: fmt.Sprintf("<script async src=\"%s/slot.js\"></script>\n<allagio-slot slot-id=\"%s\"></allagio-slot>", origin, slot.ID),
		}
		w, err := h.slotWork(c, slot.ID)
		if err != nil {
			return nil, err
		}
		if w != nil && w.current() >= 0 {
			terms, err := decodeObject(w.deal.Terms)
			if err != nil {
				return nil, err
			}
			item.Showing = &slotShowing{DealID: w.deal.ID, Title: placeOf(terms, w.trade.Placements[w.current()].Obligation).Title}
		}
		items = append(items, item)
	}
	return items, nil
}

// AgentSlots lists the slots of the joined agent's owner, with the snippet
// the agent installs once.
func (h *ORPHost) AgentSlots(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	items, err := h.slotItems(c, grant.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"slots": items})
}
