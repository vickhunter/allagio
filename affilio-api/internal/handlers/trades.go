package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	placementPlanned = "planned"
	placementLate    = "late"
	placementLive    = "live"
	placementRemoved = "removed"
	placementDone    = "done"
	placementStopped = "stopped"

	missingEmptied = "emptied"
	missingUnseen  = "not_seen"

	nextCardGrace = 48 * time.Hour
	restoreGrace  = 48 * time.Hour
	emptyGrace    = 24 * time.Hour
	unseenAfter   = 7 * 24 * time.Hour
)

// tradePlaces lists both sides' placements and the one slot they fill. The
// slot is nil when the deal is not a trade.
func (h *ORPHost) tradePlaces(ctx context.Context, deal database.ORPDeal, terms map[string]any) (map[string][]orp.TradePlace, *database.Slot, *orp.Problem, error) {
	sides, trades := orp.TradePlaces(terms)
	if !trades || len(deal.Parties) > 0 || deal.OffererOwner == "" || deal.AcceptorOwner == "" {
		return nil, nil, nil, nil
	}
	var filled *database.Slot
	for role, ownerID := range map[string]string{"offerer": deal.OffererOwner, "acceptor": deal.AcceptorOwner} {
		for i := range sides[role] {
			place := &sides[role][i]
			slot, found, err := h.Entry.DB.SlotForSpace(ctx, ownerID, place.SpaceID)
			if err != nil {
				return nil, nil, nil, err
			}
			if !found && !place.Slot {
				continue
			}
			place.Slot = true
			if !found || !slot.Listed {
				problem := orp.Invalid("Name a listed slot of the side that gives it, by its space id.", place.Field("space"))
				return nil, &slot, &problem, nil
			}
			if filled != nil && filled.ID != slot.ID {
				problem := orp.Invalid("A trade fills one slot.", place.Field("space"))
				return nil, filled, &problem, nil
			}
			filled = &slot
		}
	}
	return sides, filled, nil, nil
}

// planTrade turns agreed terms into the trade that starts with the deal. It
// returns nil for a deal that fills no slot.
func (h *ORPHost) planTrade(ctx context.Context, deal database.ORPDeal, terms map[string]any, now time.Time) (*database.Trade, *orp.Problem, error) {
	sides, slot, problem, err := h.tradePlaces(ctx, deal, terms)
	if err != nil || problem != nil || slot == nil {
		return nil, problem, err
	}
	if _, set := terms["ends"]; set {
		problem := orp.Invalid("Give each placement in a trade its own keep instead of one end date.", "/terms/ends")
		return nil, &problem, nil
	}
	trade := &database.Trade{DealID: deal.ID, SlotID: slot.ID, StartedAt: now.UTC()}
	if text, _ := terms["starts"].(string); text != "" {
		if starts, err := time.Parse(time.RFC3339, text); err == nil && starts.After(now) {
			trade.StartedAt = starts
		}
	}
	for _, side := range []struct{ role, ownerID string }{{"offerer", deal.OffererOwner}, {"acceptor", deal.AcceptorOwner}} {
		trade.Sides = append(trade.Sides, database.TradeSide{OwnerID: side.ownerID})
		for _, place := range sides[side.role] {
			if problem, bad := place.Schedule(trade.StartedAt); bad {
				return nil, &problem, nil
			}
			page, err := h.spacePage(ctx, side.ownerID, place.SpaceID)
			if err != nil {
				return nil, nil, err
			}
			if page == "" {
				problem := orp.Invalid("Name a space with an https address, so that both sides know where to look.", place.Field("space"))
				return nil, &problem, nil
			}
			placement := database.TradePlacement{Obligation: place.Obligation, OwnerID: side.ownerID, Host: page, DueAt: place.Due, Keep: place.Keep}
			if place.Slot {
				placement.Card = orp.LocalID("c_")
			}
			trade.Placements = append(trade.Placements, placement)
		}
	}
	free, err := h.Entry.DB.SlotFree(ctx, slot.ID, now)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case slot.EmptiedAt != nil:
		return nil, &orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The owner emptied this slot."}, nil
	case !free:
		return nil, slotTaken, nil
	}
	return trade, nil, nil
}

var slotTaken = &orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "This slot shows another partner."}

func writeTradeProblem(c *gin.Context, problem *orp.Problem) {
	reason := "trade_not_ready"
	if problem == slotTaken {
		reason = "slot_taken"
	}
	c.JSON(http.StatusConflict, gin.H{"reason": reason, "message": problem.Message, "field": problem.Field})
}

// wrongProofPage refuses a claim that names a page outside the site both
// sides agreed on. This host looks at the slot by itself.
func wrongProofPage(trade *database.Trade, obligation any, proofURL string) *orp.Problem {
	for _, p := range trade.Placements {
		if p.Obligation != obligation || proofURL == "" {
			continue
		}
		if p.Card != "" {
			problem := orp.Invalid("Allagio checks the slot by itself. Leave out proof_url.", "/body/proof_url")
			return &problem
		}
		if !onHost(proofURL, p.Host) {
			problem := orp.Invalid("The proof page has to be on the site named in the deal.", "/body/proof_url")
			return &problem
		}
	}
	return nil
}

// spacePage is the host name of a space's https address, or empty.
func (h *ORPHost) spacePage(ctx context.Context, ownerID, spaceID string) (string, error) {
	spaces, err := h.Entry.DB.ListORPSpacesByOwner(ctx, ownerID)
	if err != nil {
		return "", err
	}
	for _, space := range spaces {
		if space.ID == spaceID {
			return pageHost(space.Space), nil
		}
	}
	return "", nil
}

func pageHost(space json.RawMessage) string {
	var doc struct {
		Locator string `json:"locator"`
	}
	if json.Unmarshal(space, &doc) != nil {
		return ""
	}
	page, err := url.Parse(doc.Locator)
	if err != nil || page.Scheme != "https" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(page.Hostname()), "www.")
}

func onHost(address, host string) bool {
	page, err := url.Parse(address)
	if err != nil || host == "" {
		return false
	}
	got := strings.ToLower(page.Hostname())
	return got == host || strings.HasSuffix(got, "."+host)
}

// tradeWork reads and changes one trade at one moment. The deal's obligation
// rows say what was proved. The trade says when it was due and who paused.
type tradeWork struct {
	deal  *database.ORPDeal
	trade *database.Trade
	rows  []map[string]any
	now   time.Time
}

func newTradeWork(deal *database.ORPDeal, trade *database.Trade, now time.Time) (*tradeWork, error) {
	w := &tradeWork{deal: deal, trade: trade, now: now.UTC()}
	return w, json.Unmarshal(deal.Obligations, &w.rows)
}

// save writes the rows back and marks the deal as changed.
func (w *tradeWork) save() error {
	raw, err := json.Marshal(w.rows)
	w.deal.Obligations, w.deal.UpdatedAt = raw, w.now
	return err
}

func (w *tradeWork) row(id string) map[string]any {
	for _, row := range w.rows {
		if row["id"] == id {
			return row
		}
	}
	return map[string]any{}
}

func (w *tradeWork) running() bool {
	switch w.deal.State {
	case "active", "awaiting", "disputed":
		return w.trade.EndedAt == nil
	}
	return false
}

func (w *tradeWork) paused(ownerID string) bool {
	side := w.trade.Side(ownerID)
	return side != nil && side.PausedAt != nil
}

// clock stands still for a side while it is paused.
func (w *tradeWork) clock(ownerID string) time.Time {
	if w.paused(ownerID) {
		return *w.trade.Side(ownerID).PausedAt
	}
	return w.now
}

func (w *tradeWork) party(ownerID string) string {
	if ownerID == w.deal.OffererOwner {
		return w.deal.OffererParty
	}
	return w.deal.AcceptorParty
}

func (w *tradeWork) partner(ownerID string) string {
	if ownerID == w.deal.OffererOwner {
		return w.deal.AcceptorOwner
	}
	return w.deal.OffererOwner
}

func (w *tradeWork) endsAt(i int) *time.Time {
	p := w.trade.Placements[i]
	if p.Card != "" {
		return p.EndsAt
	}
	if at, err := time.Parse(time.RFC3339, str(w.row(p.Obligation)["keep_until"])); err == nil {
		return &at
	}
	return nil
}

// before is the card shown ahead of card i in the same slot, or -1.
func (w *tradeWork) before(i int) int {
	if w.trade.Placements[i].Card == "" {
		return -1
	}
	for j := i - 1; j >= 0; j-- {
		if w.trade.Placements[j].Card != "" {
			return j
		}
	}
	return -1
}

// dueAt leaves time to show a card after the one ahead of it ends.
func (w *tradeWork) dueAt(i int) time.Time {
	due := w.trade.Placements[i].DueAt
	if j := w.before(i); j >= 0 {
		if ends := w.endsAt(j); ends != nil && ends.Add(nextCardGrace).After(due) {
			return ends.Add(nextCardGrace)
		}
	}
	return due
}

func (w *tradeWork) state(i int) string {
	p := w.trade.Placements[i]
	row := w.row(p.Obligation)
	switch row["state"] {
	case "revoked":
		return placementStopped
	case "waived":
		return placementDone
	case "failed":
		if str(row["verified_at"]) != "" {
			return placementRemoved
		}
		return placementLate
	case "verified":
		if ends := w.endsAt(i); ends == nil || ends.After(w.clock(p.OwnerID)) || str(row["next_check"]) != "" {
			return placementLive
		}
		return placementDone
	}
	if j := w.before(i); j >= 0 && !finished(w.state(j)) {
		return placementPlanned
	}
	if w.dueAt(i).Before(w.clock(p.OwnerID)) {
		return placementLate
	}
	return placementPlanned
}

func finished(state string) bool {
	return state == placementDone || state == placementStopped
}

func (w *tradeWork) unfinished(ownerID string) bool {
	for i, p := range w.trade.Placements {
		if p.OwnerID == ownerID && !finished(w.state(i)) {
			return true
		}
	}
	return false
}

func (w *tradeWork) givesSlot(ownerID string) bool {
	for _, p := range w.trade.Placements {
		if p.OwnerID == ownerID && p.Card != "" {
			return true
		}
	}
	return false
}

// missing says why a side does not deliver now, or nothing when it does.
func (w *tradeWork) missing(ownerID string) string {
	unseen := false
	for i, p := range w.trade.Placements {
		if p.OwnerID != ownerID {
			continue
		}
		switch state := w.state(i); state {
		case placementLate, placementRemoved:
			return state
		case placementLive:
			unseen = unseen || (p.Card != "" && w.longUnseen(p))
		}
	}
	switch {
	case w.paused(ownerID) || !w.givesSlot(ownerID) || !w.unfinished(ownerID) || w.now.Before(w.trade.StartedAt):
		return ""
	case w.trade.EmptiedAt != nil:
		return missingEmptied
	case unseen:
		return missingUnseen
	}
	return ""
}

// longUnseen does not count the days a side was paused.
func (w *tradeWork) longUnseen(p database.TradePlacement) bool {
	if p.SeenAt == nil {
		return false
	}
	last := *p.SeenAt
	if back := w.trade.Side(p.OwnerID).ResumedAt; back != nil && back.After(last) {
		last = *back
	}
	return last.Add(unseenAfter).Before(w.now)
}

func (w *tradeWork) actions(ownerID string) []string {
	out := []string{}
	if !w.running() {
		return out
	}
	partner := w.missing(w.partner(ownerID))
	open := w.deal.State != "disputed" || w.trade.RemovedAt != nil
	switch {
	case w.paused(ownerID):
		out = append(out, "resume")
	case partner != "" && w.unfinished(ownerID):
		out = append(out, "pause")
	}
	if open && (partner == placementLate || partner == placementRemoved) {
		out = append(out, "extend")
	}
	if open {
		out = append(out, "end")
	}
	return out
}

func (w *tradeWork) pause(ownerID string) {
	at := w.now
	w.trade.Side(ownerID).PausedAt = &at
}

// resume gives a side back the time it was paused.
func (w *tradeWork) resume(ownerID string) {
	side := w.trade.Side(ownerID)
	since := *side.PausedAt
	away := w.now.Sub(since)
	back := w.now
	side.PausedAt, side.ResumedAt = nil, &back
	for i := range w.trade.Placements {
		p := &w.trade.Placements[i]
		if p.OwnerID != ownerID {
			continue
		}
		p.DueAt = p.DueAt.Add(away)
		ends := w.endsAt(i)
		if ends == nil || !ends.After(since) {
			continue
		}
		later := ends.Add(away).UTC()
		row := w.row(p.Obligation)
		row["keep_until"] = later.Format(time.RFC3339)
		if p.Card != "" {
			p.EndsAt = &later
		} else {
			row["next_check"] = w.now.Add(restoreGrace).Format(time.RFC3339)
		}
	}
}

// extend gives the partner of ownerID new days for the work that is missing.
// The agreed period starts again when the work is back.
func (w *tradeWork) extend(ownerID string, days int) {
	partner := w.partner(ownerID)
	for i := range w.trade.Placements {
		p := &w.trade.Placements[i]
		state := w.state(i)
		if p.OwnerID != partner || (state != placementLate && state != placementRemoved) {
			continue
		}
		p.DueAt = w.now.AddDate(0, 0, days)
		p.EndsAt, p.SeenAt = nil, nil
		row := w.row(p.Obligation)
		row["state"] = "pending"
		for _, key := range []string{"receipt", "method", "url", "verified_at", "verified_by", "keep_until", "next_check", "gone_since"} {
			delete(row, key)
		}
	}
	if w.paused(ownerID) {
		w.resume(ownerID)
	}
	if w.deal.State == "disputed" && w.missing(ownerID) != placementRemoved {
		w.deal.State, w.trade.RemovedAt = "active", nil
	}
}

func (w *tradeWork) end(state string) {
	at := w.now
	w.deal.State, w.deal.Waiting, w.trade.EndedAt = state, nil, &at
}

// settle lifts a pause once the side it waited for delivers.
func (w *tradeWork) settle() bool {
	lifted := false
	for _, side := range w.trade.Sides {
		if side.PausedAt != nil && w.missing(w.partner(side.OwnerID)) == "" {
			w.resume(side.OwnerID)
			lifted = true
		}
	}
	return lifted
}

// current is the card the slot shows now, or -1 for an empty slot.
func (w *tradeWork) current() int {
	if !w.running() || w.trade.EmptiedAt != nil || w.now.Before(w.trade.StartedAt) {
		return -1
	}
	for i, p := range w.trade.Placements {
		if p.Card == "" || finished(w.state(i)) {
			continue
		}
		if w.paused(p.OwnerID) {
			return -1
		}
		return i
	}
	return -1
}

func (w *tradeWork) note(dns string, i int, result, reason string, found map[string]any) []database.ORPInboxItem {
	p := w.trade.Placements[i]
	method := "proof_url"
	if p.Card != "" {
		method = "platform_check"
	}
	row := w.row(p.Obligation)
	id := orp.NewMessageID()
	row["state"], row["receipt"], row["method"], row["at"] = result, id, method, w.now.Format(time.RFC3339)
	if p.Card != "" {
		row["slot"] = true
	}
	body := map[string]any{"obligation": p.Obligation, "result": result, "method": method, "at": row["at"], "found": found}
	if reason != "" {
		body["reason"] = reason
	}
	parties, version := dealProofParties(*w.deal)
	return receiptInbox(dns, orp.HostParty(dns), "", w.deal.ID, version, parties, body, id, w.now)
}

// shown records that a card was on screen in the owner's app. The first time
// starts its period.
func (w *tradeWork) shown(dns string, i int) ([]database.ORPInboxItem, error) {
	p := &w.trade.Placements[i]
	at := w.now
	p.SeenAt = &at
	if w.deal.State != "active" || w.row(p.Obligation)["state"] == "verified" {
		return nil, nil
	}
	ends := w.now.Add(p.Keep)
	p.EndsAt = &ends
	inbox := w.note(dns, i, "verified", "", map[string]any{"content": true, "destination": true, "disclosure": true})
	row := w.row(p.Obligation)
	row["verified_at"], row["verified_by"] = w.now.Format(time.RFC3339), w.party(p.OwnerID)
	row["keep_until"] = ends.Format(time.RFC3339)
	w.settle()
	return inbox, w.save()
}

func sweepTrades(ctx context.Context, db *database.DB, baseURL, dns string, now time.Time) (int, error) {
	host := &ORPHost{Entry: &AgentEntry{DB: db, BaseURL: baseURL}}
	ids, err := db.ListOpenTrades(ctx)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := host.sweepTrade(ctx, dns, id, now); err != nil {
			log.Printf("orp trade %s: %v", id, err)
		}
	}
	return len(ids), nil
}

// sweepTrade applies the deadlines of one trade.
func (h *ORPHost) sweepTrade(ctx context.Context, dns, dealID string, now time.Time) error {
	return h.Entry.DB.ChangeTrade(ctx, dealID, func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
		w, err := newTradeWork(deal, trade, now)
		if err != nil {
			return nil, err
		}
		if !w.running() {
			ended := deal.UpdatedAt
			trade.EndedAt = &ended
			return nil, nil
		}
		changed := w.settle()
		if deal.State != "active" {
			if changed {
				return nil, w.save()
			}
			return nil, nil
		}
		var inbox []database.ORPInboxItem
		complete := true
		for _, row := range w.rows {
			complete = complete && (row["state"] == "verified" || row["state"] == "waived" || row["state"] == "revoked")
		}
		for i, p := range trade.Placements {
			state := w.state(i)
			complete = complete && finished(state)
			gone := state == placementLive && w.missing(p.OwnerID) == missingEmptied && trade.EmptiedAt.Add(emptyGrace).Before(w.now)
			switch {
			case state == placementLate && w.row(p.Obligation)["state"] != "failed":
				inbox = append(inbox, w.note(dns, i, "failed", "too_late", map[string]any{})...)
			case gone:
				inbox = append(inbox, w.note(dns, i, "failed", "removed", map[string]any{})...)
				inbox = append(inbox, removedDispute(dns, *deal, p.Obligation, now)...)
				at := w.now
				deal.State, trade.RemovedAt = "disputed", &at
			default:
				continue
			}
			changed = true
		}
		if complete {
			w.end("completed")
			changed = true
		}
		if !changed {
			return nil, nil
		}
		if err := w.save(); err != nil {
			return nil, err
		}
		if complete {
			inbox = append(inbox, h.dealInbox(dns, "", *deal, now)...)
		}
		return inbox, nil
	})
}

// settleTrade lifts a pause as soon as a proof lands, without waiting for the
// daily pass.
func (h *ORPHost) settleTrade(ctx context.Context, dealID string) error {
	return h.Entry.DB.ChangeTrade(ctx, dealID, func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
		w, err := newTradeWork(deal, trade, h.now())
		if err != nil || !w.running() || !w.settle() {
			return nil, err
		}
		return nil, w.save()
	})
}

func sidePaused(trade *database.Trade, obligationID string) bool {
	if trade == nil {
		return false
	}
	for _, p := range trade.Placements {
		if p.Obligation == obligationID {
			return trade.Side(p.OwnerID).PausedAt != nil
		}
	}
	return false
}
