package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"slices"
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
	placementOpen    = "not_settled"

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

// disputeWork works on the disputes of the same deal and shares its rows. Call
// keep afterwards.
func (w *tradeWork) disputeWork(dns string) (*disputeWork, error) {
	d, err := newDisputeWork(w.deal, w.trade.Disputes, dns, w.now)
	if err == nil {
		d.rows = w.rows
	}
	return d, err
}

func (w *tradeWork) keep(d *disputeWork) {
	w.trade.Disputes, w.trade.Payouts = d.disputes, d.payouts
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

// before is the card shown ahead of card i in the same slot, or -1. A card that
// is up stays up, also when one ahead of it may be shown again.
func (w *tradeWork) before(i int) int {
	if w.trade.Placements[i].Card == "" {
		return -1
	}
	if j := w.liveCard(); j > i {
		return j
	}
	for j := i - 1; j >= 0; j-- {
		if w.trade.Placements[j].Card != "" && !w.over(j) {
			return j
		}
	}
	return -1
}

// liveCard is the card whose period runs, or -1.
func (w *tradeWork) liveCard() int {
	return slices.IndexFunc(w.trade.Placements, func(p database.TradePlacement) bool {
		return p.Card != "" && w.row(p.Obligation)["state"] == "verified" && (p.EndsAt == nil || p.EndsAt.After(w.clock(p.OwnerID)))
	})
}

func (w *tradeWork) over(i int) bool { return w.row(w.trade.Placements[i].Obligation)["over"] == true }

// dueAt leaves time to show a card after the one ahead of it ends.
func (w *tradeWork) dueAt(i int) time.Time {
	due := w.trade.Placements[i].DueAt
	if j := w.before(i); j >= 0 {
		if ends := w.endsAt(j); ends != nil && ends.Add(nextCardGrace).After(due) {
			due = ends.Add(nextCardGrace)
		}
	}
	for j, p := range w.trade.Placements[:i] {
		if w.trade.Placements[i].Card == "" || p.Card == "" || !w.over(j) {
			continue
		}
		if failed, err := time.Parse(time.RFC3339, str(w.row(p.Obligation)["removed_at"])); err == nil && failed.Add(nextCardGrace).After(due) {
			due = failed.Add(nextCardGrace)
		}
	}
	return due
}

func (w *tradeWork) state(i int) string {
	p := w.trade.Placements[i]
	row := w.row(p.Obligation)
	if row["unsettled"] == true {
		return placementOpen
	}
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
	return state == placementDone || state == placementStopped || state == placementOpen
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
func (w *tradeWork) extend(d *disputeWork, ownerID string, days int) {
	partner := w.partner(ownerID)
	for i := range w.trade.Placements {
		p := &w.trade.Placements[i]
		state := w.state(i)
		if p.OwnerID != partner || (state != placementLate && state != placementRemoved) {
			continue
		}
		p.DueAt = w.now.AddDate(0, 0, days)
		p.EndsAt, p.SeenAt = nil, nil
		d.startAgain(w.row(p.Obligation))
		if open := d.openOn(p.Obligation); open != nil {
			open.WayOut = "redo"
			d.end(open, database.DisputeSettled, nil)
		}
	}
	if w.paused(ownerID) {
		w.resume(ownerID)
	}
}

// stop ends the trade on one side's word. Work that was still missing is no
// longer due, and nobody is blamed for it.
func (w *tradeWork) stop(d *disputeWork) {
	for i := range d.disputes {
		open := &d.disputes[i]
		switch {
		case open.EndedAt != nil:
		case open.RepairBy != nil:
			d.startAgain(w.row(open.Obligation))
			w.row(open.Obligation)["state"] = "revoked"
			d.movePay(open.Obligation, "reversed", nil)
			found := false
			d.end(open, database.DisputeChecked, &found)
		default:
			d.leaveUnsettled(open)
		}
	}
	w.end("revoked")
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
	live := w.liveCard()
	for i, p := range w.trade.Placements {
		if p.Card == "" || finished(w.state(i)) || w.over(i) || live >= 0 && i != live {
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
func (w *tradeWork) shown(d *disputeWork, dns string, i int) ([]database.ORPInboxItem, error) {
	p := &w.trade.Placements[i]
	at := w.now
	p.SeenAt = &at
	row := w.row(p.Obligation)
	if (w.deal.State != "active" && w.deal.State != "disputed") || row["state"] == "verified" {
		return nil, nil
	}
	if open := d.openOn(p.Obligation); open != nil && open.RepairBy != nil {
		w.refilled(d, i)
		w.settle()
		w.keep(d)
		return d.inbox, w.save()
	}
	ends := w.now.Add(p.Keep)
	p.EndsAt = &ends
	inbox := w.note(dns, i, "verified", "", cardFound())
	delete(row, "unsettled")
	row["verified_at"], row["verified_by"] = w.now.Format(time.RFC3339), w.party(p.OwnerID)
	row["keep_until"] = ends.Format(time.RFC3339)
	w.settle()
	return inbox, w.save()
}

func cardFound() map[string]any {
	return map[string]any{"content": true, "destination": true, "disclosure": true}
}

// refilled ends the time to repair of a card whose slot shows it again.
func (w *tradeWork) refilled(d *disputeWork, i int) {
	p := &w.trade.Placements[i]
	row := w.row(p.Obligation)
	d.sawPresent(row, cardFound())
	if until, err := time.Parse(time.RFC3339, str(row["keep_until"])); err == nil {
		p.EndsAt = &until
	}
}

func (h *ORPHost) sweepTrades(ctx context.Context, dns string, now time.Time) (int, error) {
	ids, err := h.Entry.DB.ListOpenTrades(ctx)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := h.sweepTrade(ctx, dns, id, now); err != nil {
			log.Printf("orp trade %s: %v", id, err)
		}
	}
	return len(ids), nil
}

// sweepTrade applies the deadlines of one trade.
func (h *ORPHost) sweepTrade(ctx context.Context, dns, dealID string, now time.Time) error {
	var d *disputeWork
	err := h.Entry.DB.ChangeTrade(ctx, dealID, func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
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
		if deal.State == "awaiting" {
			if changed {
				return nil, w.save()
			}
			return nil, nil
		}
		if d, err = w.disputeWork(dns); err != nil {
			return nil, err
		}
		var inbox []database.ORPInboxItem
		for i, p := range trade.Placements {
			row, open := w.row(p.Obligation), d.openOn(p.Obligation)
			repairing := p.Card != "" && open != nil && open.RepairBy != nil && !w.paused(p.OwnerID)
			gone := p.Card != "" && w.state(i) == placementLive && w.missing(p.OwnerID) == missingEmptied && trade.EmptiedAt.Add(emptyGrace).Before(w.now)
			switch {
			case repairing && trade.EmptiedAt == nil:
				w.refilled(d, i)
			case gone:
				row["gone_since"] = trade.EmptiedAt.UTC().Format(time.RFC3339)
				d.sawMissing(row)
			case repairing:
				d.sawMissing(row)
			case w.state(i) == placementLate && row["state"] != "failed" && open == nil:
				inbox = append(inbox, w.note(dns, i, "failed", "too_late", map[string]any{})...)
				changed = true
			}
		}
		w.keep(d)
		complete := deal.State == "active" && w.complete()
		if complete {
			w.end("completed")
		}
		if !changed && !complete && !d.changed {
			return nil, nil
		}
		if err := w.save(); err != nil {
			return nil, err
		}
		inbox = append(inbox, d.inbox...)
		if complete || len(d.inbox) > 0 {
			inbox = append(inbox, h.dealInbox(dns, "", *deal, now)...)
		}
		return inbox, nil
	})
	if err == nil && d != nil {
		h.spread(d, h.notifyOwnerNow)
	}
	return err
}

// complete reports whether nothing is left to do. What a dispute could not
// settle does not hold back the rest (DS08).
func (w *tradeWork) complete() bool {
	for _, row := range w.rows {
		if row["state"] != "verified" && row["state"] != "waived" && row["state"] != "revoked" && row["unsettled"] != true {
			return false
		}
	}
	for i := range w.trade.Placements {
		if !finished(w.state(i)) {
			return false
		}
	}
	return true
}

// liftPause lifts a pause as soon as a proof lands, without waiting for the
// daily pass.
func (h *ORPHost) liftPause(ctx context.Context, dealID string) {
	err := h.Entry.DB.ChangeTrade(ctx, dealID, func(deal *database.ORPDeal, trade *database.Trade) ([]database.ORPInboxItem, error) {
		w, err := newTradeWork(deal, trade, h.now())
		if err != nil || !w.running() || !w.settle() {
			return nil, err
		}
		return nil, w.save()
	})
	if err != nil {
		log.Printf("orp trade %s: %v", dealID, err)
	}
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
