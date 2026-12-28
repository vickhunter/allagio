package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	answerWindow  = 7 * 24 * time.Hour
	disputeWindow = 14 * 24 * time.Hour
	repairWindow  = 7 * 24 * time.Hour
	secondLook    = 24 * time.Hour
	remindBefore  = 2 * 24 * time.Hour
	lookAnew      = 7 * 24 * time.Hour

	maxWithdrawn    = 2
	maxDisputeNotes = 20
)

// disputeWork reads and changes the disputes of one deal at one moment. The
// obligation rows are the ones stored on the deal.
type disputeWork struct {
	deal     *database.ORPDeal
	disputes []database.ORPDispute
	rows     []map[string]any
	terms    map[string]any
	dns      string
	now      time.Time
	readAt   time.Time
	minted   map[string]time.Time
	payouts  []database.PayoutMove
	again    map[string]time.Time
	inbox    []database.ORPInboxItem
	news     []disputeNews
	review   *database.CheckReview
	changed  bool
}

// disputeNews is something an owner has to know about a dispute.
type disputeNews struct {
	party string
	event string
	text  string
}

func newDisputeWork(deal *database.ORPDeal, disputes []database.ORPDispute, dns string, now time.Time) (*disputeWork, error) {
	w := &disputeWork{deal: deal, disputes: disputes, dns: dns, now: now.UTC(), readAt: deal.UpdatedAt, again: map[string]time.Time{}}
	if err := json.Unmarshal(deal.Obligations, &w.rows); err != nil {
		return nil, err
	}
	var err error
	w.terms, err = decodeObject(deal.Terms)
	return w, err
}

func (h *ORPHost) loadDisputeWork(ctx context.Context, deal *database.ORPDeal, dns string, now time.Time) (*disputeWork, error) {
	disputes, err := h.Entry.DB.ORPDisputes(ctx, deal.ID)
	if err != nil {
		return nil, err
	}
	w, err := newDisputeWork(deal, disputes, dns, now)
	if err != nil {
		return nil, err
	}
	w.minted, err = h.Entry.DB.LastORPPayouts(ctx, deal.ID)
	return w, err
}

// change is what has to be stored.
func (w *disputeWork) change() (database.DealChange, error) {
	raw, err := json.Marshal(w.rows)
	w.deal.Obligations, w.deal.UpdatedAt = raw, w.now
	return database.DealChange{Deal: *w.deal, ReadAt: w.readAt, Disputes: w.disputes, Payouts: w.payouts, Again: w.again, Review: w.review}, err
}

func (h *ORPHost) saveDisputeWork(ctx context.Context, w *disputeWork) (bool, error) {
	if !w.changed {
		return true, nil
	}
	change, err := w.change()
	if err != nil {
		return false, err
	}
	if len(w.inbox) > 0 {
		change.Inbox = append(w.inbox, h.dealInbox(w.dns, "", *w.deal, w.now)...)
	}
	return h.Entry.DB.SaveDeal(ctx, change)
}

func (w *disputeWork) stamp() string { return w.now.Format(time.RFC3339) }

func (w *disputeWork) row(obligation string) map[string]any {
	for _, row := range w.rows {
		if row["id"] == obligation {
			return row
		}
	}
	return nil
}

func (w *disputeWork) isPay(obligation string) bool {
	return orp.ObligationMap(w.terms, obligation)["action"] == "pay"
}

func (w *disputeWork) openOn(obligation string) *database.ORPDispute {
	for i := range w.disputes {
		if d := &w.disputes[i]; d.EndedAt == nil && d.Obligation == obligation {
			return d
		}
	}
	return nil
}

func (w *disputeWork) anyOpen() bool {
	return slices.ContainsFunc(w.disputes, func(d database.ORPDispute) bool { return d.EndedAt == nil })
}

func (w *disputeWork) movePay(obligation, state string, until *time.Time) {
	w.payouts = append(w.payouts, database.PayoutMove{Obligation: obligation, Pay: w.isPay(obligation), State: state, Until: until})
}

// revivePay holds the money of work again, also when it was cancelled before.
func (w *disputeWork) revivePay(obligation string) {
	w.payouts = append(w.payouts, database.PayoutMove{Obligation: obligation, State: "held", Restore: true})
}

func (w *disputeWork) tell(parties []string, event, text string) {
	for _, party := range parties {
		w.news = append(w.news, disputeNews{party: party, event: event, text: text})
	}
}

func (w *disputeWork) others(party string) []string { return dealCounterparties(*w.deal, party) }

func day(at time.Time) string { return at.UTC().Format("2 January 2006") }

// open starts a dispute and holds the money that rests on the obligation. The
// money of a disputed payment itself stays as it is.
func (w *disputeWork) open(opener, obligation, claim string) *database.ORPDispute {
	w.disputes = append(w.disputes, database.ORPDispute{
		ID: orp.LocalID("dsp_"), DealID: w.deal.ID, Obligation: obligation, Opener: opener, Claim: claim,
		StateBefore: str(w.row(obligation)["state"]), OpenedAt: w.now, EndsAt: w.now.Add(disputeWindow),
	})
	w.deal.State, w.changed = "disputed", true
	if !w.isPay(obligation) {
		w.movePay(obligation, "held", nil)
	}
	return &w.disputes[len(w.disputes)-1]
}

// end closes a dispute and tells both sides how (DS07).
func (w *disputeWork) end(d *database.ORPDispute, outcome string, found *bool) {
	at := w.now
	d.EndedAt, d.Outcome, d.Found = &at, outcome, found
	w.changed = true
	if w.deal.State == "disputed" && !w.anyOpen() {
		w.deal.State = "active"
	}
	if outcome == database.DisputeWithdrawn {
		return
	}
	resolution, text := w.resolution(d)
	w.inbox = append(w.inbox, hostDispute(w.dns, *w.deal, map[string]any{
		"action": "resolve", "dispute": d.ID, "obligation": d.Obligation, "resolution": resolution,
	}, w.now)...)
	w.tell(w.others(""), "ended", text)
}

// resolution words an ending for the protocol. Only a check can put one side
// at fault (DS11).
func (w *disputeWork) resolution(d *database.ORPDispute) (map[string]any, string) {
	outcome, remedy, text := "split", "none", ""
	fault := ""
	switch {
	case d.Outcome == database.DisputeSettled:
		remedy, text = d.WayOut, "Settled. Both sides agreed."
	case d.Outcome == database.DisputeNotSettled:
		text = "Not settled. This blames nobody, and nothing that Allagio checked changes."
		if d.AnswerBy != nil && d.AnsweredAt == nil {
			text += " No answer came."
		}
	case *d.Found:
		outcome, text = "rejected", "Checked. Allagio found the work."
		if obligor, _ := database.ObligationObligor(*w.deal, d.Obligation); d.Opener == obligor {
			outcome = "upheld"
		}
	default:
		outcome, remedy, text = "upheld", "void", "Checked. Allagio did not find the work."
		if w.row(d.Obligation)["state"] == "failed" {
			fault, _ = database.ObligationObligor(*w.deal, d.Obligation)
		}
		if obligor, _ := database.ObligationObligor(*w.deal, d.Obligation); d.Opener == obligor {
			outcome = "rejected"
		}
	}
	if remedy == "" {
		remedy = "none"
	}
	resolution := map[string]any{"outcome": outcome, "remedy": remedy, "note": text}
	if fault != "" {
		resolution["at_fault"] = fault
	}
	return resolution, text
}

// checkable reports whether this host can settle the claim by looking at a
// public page (DS04).
func (w *disputeWork) checkable(obligation, claim string) bool {
	if !lookable(w.row(obligation)) {
		return false
	}
	switch claim {
	case "not_done", "removed_early", "disclosure_missing", "bad_receipt":
		return true
	case "content_mismatch":
		return orp.ObligationMap(w.terms, obligation)["action"] == "comment"
	}
	return false
}

func (w *disputeWork) receipt(row map[string]any, result, reason string, found map[string]any) string {
	id := orp.NewMessageID()
	body := map[string]any{
		"obligation": row["id"], "result": result, "method": row["method"], "at": w.stamp(), "found": found,
	}
	if reason != "" {
		body["reason"] = reason
	}
	for _, key := range []string{"url", "next_check"} {
		if value := str(row[key]); value != "" && (key == "url" || result == "verified") {
			body[key] = value
		}
	}
	parties, version := dealProofParties(*w.deal)
	w.inbox = append(w.inbox, receiptInbox(w.dns, orp.HostParty(w.dns), "", w.deal.ID, version, parties, body, id, w.now)...)
	return id
}

func (w *disputeWork) lookAgain(row map[string]any, from time.Time) {
	if str(row["url"]) != "" {
		row["next_check"] = from.Add(secondLook).UTC().Format(time.RFC3339)
	}
	w.changed = true
}

// sawUnreadable books another look. A page that cannot be read is no evidence
// for either side (DS05).
func (w *disputeWork) sawUnreadable(row map[string]any, reason string) {
	if row["unread_since"] == nil {
		row["unread_since"] = w.stamp()
		w.receipt(row, "partial", reason, map[string]any{})
		w.tellUnreadable(str(row["id"]))
	}
	w.extendRepair(row)
	w.lookAgain(row, w.now)
}

func (w *disputeWork) tellUnreadable(obligation string) {
	everyone, text := w.others(""), "Allagio can't open the page of a mention right now. That counts against nobody, and the agreed time stands still."
	if d := w.openOn(obligation); d != nil && d.RepairBy != nil {
		obligor, _ := database.ObligationObligor(*w.deal, obligation)
		w.tell([]string{obligor}, "unreadable", "Allagio can't open the page to see whether the mention is back. Make sure that everyone can open it. If that doesn't work in time, the mention counts as missing.")
		everyone, text = w.others(obligor), "Allagio can't open the page to see whether the mention is back. It keeps trying every day."
	}
	w.tell(everyone, "unreadable", text)
}

// extendRepair adds a day to a repair time that runs out while the page cannot
// be read, up to twice the time. After that, the two looks that found nothing
// decide.
func (w *disputeWork) extendRepair(row map[string]any) {
	d := w.openOn(str(row["id"]))
	if d == nil || d.RepairBy == nil {
		return
	}
	next := w.now.Add(secondLook)
	gone, err := time.Parse(time.RFC3339, str(row["gone_since"]))
	if err != nil {
		gone = d.OpenedAt
	}
	if next.After(gone.Add(secondLook+2*repairWindow)) || !next.After(*d.RepairBy) {
		return
	}
	d.RepairBy = &next
	if next.After(d.EndsAt) {
		d.EndsAt = next
	}
}

// sawMissing acts on work that was not there. Only a second look, at least a
// day later, counts (DS05).
func (w *disputeWork) sawMissing(row map[string]any) {
	d := w.openOn(str(row["id"]))
	since, err := time.Parse(time.RFC3339, str(row["gone_since"]))
	if unread, unreadErr := time.Parse(time.RFC3339, str(row["unread_since"])); unreadErr == nil {
		delete(row, "unread_since")
		if err != nil {
			w.extendKeep(row, w.now.Sub(unread))
		}
	}
	switch {
	case err != nil:
		row["gone_since"] = w.stamp()
		w.lookAgain(row, w.now)
	case w.now.Before(since.Add(secondLook)):
		w.lookAgain(row, since)
	case row["state"] == "verified" && row["repaired"] != true:
		w.startRepair(row)
		w.lookAgain(row, w.now)
	case d != nil && d.RepairBy != nil && w.now.Before(*d.RepairBy):
		w.lookAgain(row, w.now)
	default:
		w.fail(row)
	}
}

// startRepair gives the side that owes the work 7 days to put it back (DS06).
func (w *disputeWork) startRepair(row map[string]any) {
	id := str(row["id"])
	d := w.openOn(id)
	if d == nil {
		d = w.open(orp.HostParty(w.dns), id, "removed_early")
		w.inbox = append(w.inbox, removedDispute(w.dns, *w.deal, d.ID, id, w.now)...)
	}
	by := w.now.Add(repairWindow)
	d.RepairBy = &by
	if by.After(d.EndsAt) {
		d.EndsAt = by
	}
	row["state"] = "failed"
	row["receipt"] = w.receipt(row, "failed", "removed", map[string]any{})
	w.changed = true
	obligor, _ := database.ObligationObligor(*w.deal, id)
	w.tell([]string{obligor}, "missing", fmt.Sprintf("Allagio looked twice and did not find what you agreed. Put it back by %s and nothing is held against you.", day(by)))
	w.tell(w.others(obligor), "missing", fmt.Sprintf("Allagio looked twice and did not find what they agreed. They have until %s to put it back, and nothing is due for it until then.", day(by)))
}

// fail records that the work is gone for good and cancels its unpaid money.
func (w *disputeWork) fail(row map[string]any) {
	id := str(row["id"])
	d := w.openOn(id)
	if d == nil {
		d = w.open(orp.HostParty(w.dns), id, "removed_early")
		w.inbox = append(w.inbox, removedDispute(w.dns, *w.deal, d.ID, id, w.now)...)
	}
	if str(row["verified_at"]) != "" {
		row["removed_at"], row["over"] = w.stamp(), true
	}
	if d.RepairBy != nil && row["unread_since"] != nil {
		w.note(d, orp.HostParty(w.dns), map[string]any{"statement": "Allagio could not open the page at the end, so it could not check a repair. It was missing when Allagio looked before."})
	}
	row["state"] = "failed"
	clearKeys(row, "next_check", "gone_since", "unread_since")
	row["receipt"] = w.receipt(row, "failed", "removed", map[string]any{})
	w.movePay(id, "reversed", nil)
	found := false
	w.end(d, database.DisputeChecked, &found)
}

// sawPresent keeps or restores proved work. Time in which the page could not be
// read or the work was missing does not count toward the agreed period.
func (w *disputeWork) sawPresent(row, found map[string]any) {
	id := str(row["id"])
	d := w.openOn(id)
	w.restore(row)
	if str(row["verified_at"]) == "" {
		w.firstProof(row)
	}
	row["state"], row["verified_at"] = "verified", w.stamp()
	delete(row, "unsettled")
	w.bookNextLook(row)
	row["receipt"] = w.receipt(row, "verified", "", found)
	w.changed = true
	if d != nil && (d.RepairBy != nil || w.checkable(id, d.Claim)) {
		there := true
		w.end(d, database.DisputeChecked, &there)
	}
}

func (w *disputeWork) firstProof(row map[string]any) {
	id := str(row["id"])
	row["verified_by"], _ = database.ObligationObligor(*w.deal, id)
	if until := keepEnd(orp.ObligationMap(w.terms, id), w.now); !until.IsZero() {
		row["keep_until"] = until.Format(time.RFC3339)
	}
}

func (w *disputeWork) bookNextLook(row map[string]any) {
	delete(row, "next_check")
	if until, err := time.Parse(time.RFC3339, str(row["keep_until"])); err == nil && str(row["url"]) != "" && w.now.Before(until) {
		row["next_check"] = recheckSchedule(w.now, until, false).UTC().Format(time.RFC3339)
	}
}

// restore gives back the time that work was missing or could not be read.
func (w *disputeWork) restore(row map[string]any) {
	since, _ := time.Parse(time.RFC3339, str(row["unread_since"]))
	if row["state"] == "failed" && str(row["verified_at"]) != "" {
		row["repaired"] = true
		if gone, err := time.Parse(time.RFC3339, str(row["gone_since"])); err == nil && (since.IsZero() || gone.Before(since)) {
			since = gone
		}
	}
	delete(row, "gone_since")
	delete(row, "unread_since")
	if !since.IsZero() {
		w.extendKeep(row, w.now.Sub(since))
	}
}

func (w *disputeWork) extendKeep(row map[string]any, away time.Duration) {
	until, err := time.Parse(time.RFC3339, str(row["keep_until"]))
	if err != nil {
		return
	}
	until = until.Add(away).UTC()
	row["keep_until"] = until.Format(time.RFC3339)
	w.movePay(str(row["id"]), "held", &until)
}

// expire ends the disputes that are over and reminds an owner whose time to
// answer runs out. paid says whether the payee confirmed a payment.
func (w *disputeWork) expire(paid func(obligation string, since time.Time) (bool, error)) error {
	for _, d := range w.disputes {
		row := w.row(d.Obligation)
		if d.Outcome != database.DisputeNotSettled || row["unsettled"] != true || !w.isPay(d.Obligation) {
			continue
		}
		done, err := paid(d.Obligation, d.OpenedAt)
		if err != nil {
			return err
		}
		if done {
			delete(row, "unsettled")
			w.changed = true
		}
	}
	for i := range w.disputes {
		d := &w.disputes[i]
		if d.EndedAt != nil {
			continue
		}
		row := w.row(d.Obligation)
		settled := false
		if w.isPay(d.Obligation) {
			var err error
			if settled, err = paid(d.Obligation, d.OpenedAt); err != nil {
				return err
			}
		}
		proved := row["state"] == "verified" && (d.StateBefore != "verified" || d.RepairBy != nil)
		switch {
		case settled:
			d.WayOut = "pay"
			w.end(d, database.DisputeSettled, nil)
		case proved && row["method"] == "attestation":
			w.end(d, database.DisputeSettled, nil)
		case proved:
			there := true
			w.end(d, database.DisputeChecked, &there)
		case d.RepairBy != nil:
			if !w.now.Before(*d.RepairBy) && row["slot"] != true && !w.lookDue(row) {
				w.fail(row)
			}
		case !w.now.Before(d.EndsAt):
			w.leaveUnsettled(d)
		case d.AnswerBy != nil && d.AnsweredAt == nil && d.RemindedAt == nil && w.now.Before(*d.AnswerBy) && !w.now.Before(d.AnswerBy.Add(-remindBefore)):
			at := w.now
			d.RemindedAt, w.changed = &at, true
			w.tell(w.others(d.Opener), "reminder", fmt.Sprintf("They say something in a deal is wrong. You can answer until %s. No answer is not taken as a yes.", day(*d.AnswerBy)))
		}
	}
	return nil
}

// leaveUnsettled ends a dispute nobody could settle. What this host checked
// stays. Anything else is open again: neither done nor cancelled (DS08).
func (w *disputeWork) leaveUnsettled(d *database.ORPDispute) {
	if row := w.row(d.Obligation); row != nil {
		state := str(row["state"])
		if state == "failed" && row["method"] == "attestation" {
			state = "claimed"
			clearKeys(row, "method", "attester", "receipt", "at")
		}
		if state == "" || state == "pending" || state == "claimed" {
			row["state"], row["unsettled"] = state, true
		}
	}
	w.end(d, database.DisputeNotSettled, nil)
}

func clearKeys(row map[string]any, keys ...string) {
	for _, key := range keys {
		delete(row, key)
	}
}

// startAgain makes an obligation due once more. That it was removed before
// stays on record (DS11).
func (w *disputeWork) startAgain(row map[string]any) {
	row["state"], row["again_at"] = "pending", w.stamp()
	clearKeys(row, "receipt", "method", "attester", "at", "url", "verified_at", "verified_by", "confirm_by",
		"keep_until", "next_check", "gone_since", "unread_since", "unsettled", "reported_at", "answered_at", "over")
}

// propose records a way out. It counts once every party agreed to it (DS03).
// committed says that the owner, or an agent allowed to accept deals, said so.
func (w *disputeWork) propose(d *database.ORPDispute, party, wayOut string, committed bool) *orp.Problem {
	if !slices.Contains(w.waysOut(d), wayOut) {
		problem := orp.Invalid("Propose one of: "+strings.Join(w.waysOut(d), ", ")+".", "/body/remedy")
		return &problem
	}
	w.changed = true
	d.Notes = slices.DeleteFunc(d.Notes, func(note database.DisputeNote) bool { return note.Party == party && note.Suggests != "" })
	if !committed {
		d.Notes = append(d.Notes, database.DisputeNote{Party: party, At: w.stamp(), Suggests: wayOut})
		text := "Your agent suggests a way out of a dispute: " + wayOutWords[wayOut] + ". It counts only if you say yes."
		if len(d.AgreedBy) > 0 && d.WayOut != wayOut {
			text = "They propose a way out of a dispute: " + wayOutWords[d.WayOut] + ". Your agent would rather " + wayOutWords[wayOut] + ", but can't propose that for you."
		}
		w.tell([]string{party}, "proposed", text)
		return nil
	}
	if d.WayOut != wayOut {
		d.WayOut, d.AgreedBy = wayOut, nil
	}
	if !slices.Contains(d.AgreedBy, party) {
		d.AgreedBy = append(d.AgreedBy, party)
	}
	missing := slices.DeleteFunc(w.others(""), func(other string) bool { return slices.Contains(d.AgreedBy, other) })
	if len(missing) == 0 {
		w.settle(d)
		return nil
	}
	w.tell(missing, "proposed", "They propose a way out of a dispute: "+wayOutWords[wayOut]+". It counts if you agree.")
	return nil
}

var wayOutWords = map[string]string{
	"redo": "do it again", "pay": "pay", "void": "end that part of the deal", "none": "change nothing",
}

func (w *disputeWork) waysOut(d *database.ORPDispute) []string {
	switch {
	case w.isPay(d.Obligation):
		return []string{"pay", "void", "none"}
	case d.RepairBy != nil:
		return []string{"redo", "pay", "void"}
	}
	return []string{"redo", "pay", "void", "none"}
}

// settle does what both sides agreed.
func (w *disputeWork) settle(d *database.ORPDispute) {
	row := w.row(d.Obligation)
	if row == nil {
		w.end(d, database.DisputeSettled, nil)
		return
	}
	proved := row["state"] == "verified" || row["state"] == "waived"
	delete(row, "unsettled")
	switch {
	case d.WayOut == "redo":
		w.startAgain(row)
		w.again[d.Obligation] = w.now.Add(repairWindow)
		w.revivePay(d.Obligation)
	case d.WayOut == "void" && !proved:
		row["state"] = "revoked"
		delete(row, "next_check")
		w.movePay(d.Obligation, "reversed", nil)
	case d.WayOut == "pay" && !proved && !w.isPay(d.Obligation):
		row["state"] = "waived"
		delete(row, "next_check")
		w.revivePay(d.Obligation)
	}
	w.end(d, database.DisputeSettled, nil)
}

// act applies one dispute message of a party.
func (w *disputeWork) act(party string, body map[string]any, committed bool) *orp.Problem {
	switch body["action"] {
	case "open":
		return w.openByParty(party, body, committed)
	case "respond":
		return w.respond(party, body, committed)
	case "withdraw":
		return w.withdraw(party, body)
	}
	problem := orp.Invalid("action must be open, respond, withdraw or resolve.", "/body/action")
	return &problem
}

func conflict(message string) *orp.Problem {
	return &orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: message}
}

const wrongState = "The deal is in the wrong state."

func (w *disputeWork) openByParty(party string, body map[string]any, committed bool) *orp.Problem {
	id, claim := str(body["obligation"]), str(body["claim"])
	if problem := w.refuseOpen(party, id, claim); problem != nil {
		return problem
	}
	d := w.open(party, id, claim)
	answerBy := w.now.Add(answerWindow)
	d.AnswerBy = &answerBy
	w.note(d, party, body)
	if w.checkable(id, claim) {
		w.row(id)["next_check"] = w.stamp()
	}
	w.tell(w.others(party), "opened", fmt.Sprintf("They say something in a deal is wrong. You can answer until %s.", day(answerBy)))
	if wayOut := str(body["remedy"]); wayOut != "" {
		if problem := w.propose(d, party, wayOut, committed); problem != nil {
			return problem
		}
	}
	return nil
}

// refuseOpen says why a party can't open a dispute now, or returns nil.
func (w *disputeWork) refuseOpen(party, id, claim string) *orp.Problem {
	row := w.row(id)
	if row == nil {
		return &orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such obligation for this sender."}
	}
	if (w.deal.State != "active" && w.deal.State != "disputed") || w.openOn(id) != nil {
		return conflict(wrongState)
	}
	if row["state"] == "revoked" || row["state"] == "waived" {
		return conflict("This part of the deal is over.")
	}
	withdrawn := 0
	for _, past := range w.disputes {
		if past.Opener != party || past.Obligation != id || w.renewed(&past, claim) {
			continue
		}
		switch past.Outcome {
		case database.DisputeWithdrawn:
			withdrawn++
		case database.DisputeChecked, database.DisputeNotSettled:
			return conflict("Your dispute about this part has ended. You can still add proof or agree on a way out.")
		}
	}
	if withdrawn >= maxWithdrawn {
		return conflict("You withdrew this dispute before. You can still add proof or agree on a way out.")
	}
	return nil
}

// renewed reports whether something new happened to an obligation since a
// dispute about it ended, so that it can be disputed again (DS17).
func (w *disputeWork) renewed(past *database.ORPDispute, claim string) bool {
	if past.EndedAt == nil {
		return false
	}
	row, ended := w.row(past.Obligation), *past.EndedAt
	since := func(key string) bool {
		at, err := time.Parse(time.RFC3339, str(row[key]))
		return err == nil && at.After(ended)
	}
	switch {
	case since("again_at"), w.minted[past.Obligation].After(ended):
		return true
	case past.Outcome == database.DisputeNotSettled:
		return since("verified_at")
	case past.Outcome == database.DisputeChecked:
		return *past.Found && w.checkable(past.Obligation, claim) && !w.now.Before(ended.Add(lookAnew))
	}
	return false
}

func (w *disputeWork) note(d *database.ORPDispute, party string, body map[string]any) {
	evidence, _ := body["evidence"].([]any)
	if text := str(body["statement"]); text != "" || len(evidence) > 0 {
		d.Notes = append(d.Notes, database.DisputeNote{Party: party, At: w.stamp(), Text: text, Evidence: evidence})
	}
}

// pick finds the dispute a message is about. ended also allows one that ended
// without being settled, because the parties can still agree later (DS08).
func (w *disputeWork) pick(body map[string]any, ended bool) (*database.ORPDispute, *orp.Problem) {
	named, obligation := str(body["dispute"]), str(body["obligation"])
	var found []*database.ORPDispute
	for i := range w.disputes {
		d := &w.disputes[i]
		if !w.canAnswer(d) || (d.EndedAt != nil && !ended) {
			continue
		}
		if d.ID == named {
			return d, nil
		}
		if obligation == "" || d.Obligation == obligation {
			found = append(found, d)
		}
	}
	if w.byID(named) != nil {
		return nil, conflict("This dispute has ended.")
	}
	if open := slices.DeleteFunc(slices.Clone(found), func(d *database.ORPDispute) bool { return d.EndedAt != nil }); len(open) > 0 {
		found = open
	}
	switch len(found) {
	case 0:
		return nil, conflict(wrongState)
	case 1:
		return found[0], nil
	}
	return nil, conflict("Name the dispute. This deal has more than one.")
}

func (w *disputeWork) respond(party string, body map[string]any, committed bool) *orp.Problem {
	wayOut := str(body["remedy"])
	d, problem := w.pick(body, wayOut != "")
	if problem != nil {
		return problem
	}
	if len(d.Notes) >= maxDisputeNotes && str(body["statement"]) != "" {
		return conflict("This dispute already has 20 statements.")
	}
	w.note(d, party, body)
	w.changed = true
	if party != d.Opener && d.AnsweredAt == nil {
		at := w.now
		d.AnsweredAt = &at
		w.tell([]string{d.Opener}, "answered", "They answered your dispute.")
	}
	if wayOut == "" {
		return nil
	}
	return w.propose(d, party, wayOut, committed)
}

func (w *disputeWork) withdraw(party string, body map[string]any) *orp.Problem {
	named := body["dispute"]
	if w.byID(str(named)) == nil {
		var mine []string
		for _, d := range w.disputes {
			if d.EndedAt == nil && d.Opener == party && (str(body["obligation"]) == "" || d.Obligation == body["obligation"]) {
				mine = append(mine, d.ID)
			}
		}
		if len(mine) == 1 {
			named = mine[0]
		}
	}
	d, problem := w.pick(map[string]any{"dispute": named, "obligation": body["obligation"]}, false)
	switch {
	case problem != nil:
		return problem
	case d.Opener != party:
		return &orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the opener may withdraw."}
	case d.RepairBy != nil:
		return conflict("Allagio checked and did not find the work. This dispute ends when it is back, when both sides agree, or in time.")
	}
	w.end(d, database.DisputeWithdrawn, nil)
	return nil
}

func (w *disputeWork) byID(id string) *database.ORPDispute {
	for i := range w.disputes {
		if w.disputes[i].ID == id {
			return &w.disputes[i]
		}
	}
	return nil
}

// lookable reports whether the work is on a page that this host can open.
func lookable(row map[string]any) bool {
	return str(row["url"]) != "" && (row["method"] == "proof_url" || row["method"] == "platform_check")
}

// lookDue reports whether it is time to look at the page of an obligation.
func (w *disputeWork) lookDue(row map[string]any) bool {
	d := w.openOn(str(row["id"]))
	if row["state"] != "verified" && d == nil {
		return false
	}
	if !lookable(row) {
		return false
	}
	next, err := time.Parse(time.RFC3339, str(row["next_check"]))
	if err != nil {
		return d != nil && d.RepairBy != nil
	}
	return !next.After(w.now)
}

// lookAt opens the page of one obligation and acts on what is there (P6).
func (h *ORPHost) lookAt(ctx context.Context, w *disputeWork, row map[string]any) {
	obligation := orp.ObligationMap(w.terms, str(row["id"]))
	method, proofURL := str(row["method"]), str(row["url"])
	if obligation == nil || proofURL == "" || (method != "proof_url" && method != "platform_check") {
		delete(row, "next_check")
		w.changed = true
		return
	}
	fetchURL := proofURL
	if method == "platform_check" {
		if _, resolved := proofMethod(obligation, proofURL); resolved != "" {
			fetchURL = resolved
		}
	}
	page, status, ok := "", 0, false
	if rendered, used := renderedTestFixture(w.dns, *w.deal, w.terms, obligation, proofURL); used {
		page, status, ok = rendered, http.StatusOK, true
	} else {
		page, status, ok = h.proofFetch()(ctx, fetchURL)
	}
	switch {
	case status == http.StatusNotFound || status == http.StatusGone:
		w.sawMissing(row)
		return
	case !ok && status >= http.StatusBadRequest:
		w.sawUnreadable(row, "not_public")
		return
	case !ok:
		w.sawUnreadable(row, "unreachable")
		return
	}
	if method == "platform_check" {
		if embed, unwrapped := embedText(page); unwrapped {
			page = embed
		}
	}
	found, missing := proofEvidence(page, method, obligation, w.terms, "", *w.deal)
	if missing == "" {
		w.sawPresent(row, found)
	} else {
		w.sawMissing(row)
	}
}

// sweepDisputes looks again at the pages that are due and ends the disputes
// that are over. It returns how many pages it looked at.
func (h *ORPHost) sweepDisputes(ctx context.Context, dns string, now time.Time) (int, error) {
	deals, err := h.Entry.DB.ListORPChecksDue(ctx, now)
	if err != nil {
		return 0, err
	}
	checked := 0
	for _, deal := range deals {
		n, err := h.sweepDeal(ctx, dns, &deal, now)
		if err != nil {
			log.Printf("orp dispute deal %s: %v", deal.ID, err)
		}
		checked += n
	}
	return checked, nil
}

func (h *ORPHost) sweepDeal(ctx context.Context, dns string, deal *database.ORPDeal, now time.Time) (int, error) {
	w, err := h.loadDisputeWork(ctx, deal, dns, now)
	if err != nil {
		return 0, err
	}
	trade, err := h.Entry.DB.GetTrade(ctx, deal.ID)
	if err != nil {
		return 0, err
	}
	checked := 0
	for _, row := range w.rows {
		if !w.lookDue(row) || sidePaused(trade, str(row["id"])) {
			continue
		}
		// A successful recheck replaces verified_at. Start any payment
		// hold from the proof already on file.
		if checked == 0 && deal.State == "active" {
			if err := h.mintPayouts(ctx, dns, deal.ID, now); err != nil {
				return 0, err
			}
		}
		checked++
		h.lookAt(ctx, w, row)
	}
	if err := w.expire(h.paidIn(ctx, deal.ID)); err != nil {
		return checked, err
	}
	saved, err := h.saveDisputeWork(ctx, w)
	if saved {
		h.spread(w, h.notifyOwnerNow)
	}
	return checked, err
}

// hostDispute is one dispute message from this host to every party.
func hostDispute(dns string, deal database.ORPDeal, body map[string]any, now time.Time) []database.ORPInboxItem {
	parties, version := dealProofParties(deal)
	var out []database.ORPInboxItem
	for _, target := range parties {
		if target.owner == "" {
			continue
		}
		raw, err := json.Marshal(map[string]any{
			"orp": version, "type": "dispute", "id": orp.NewMessageID(),
			"ts": orp.Stamp(now), "from": orp.HostParty(dns), "to": target.party,
			"deal": deal.ID, "body": body,
		})
		if err != nil {
			continue
		}
		var value any
		if err := json.Unmarshal(raw, &value); err == nil {
			if _, problem, ok := orp.ParseEnvelope(value); !ok {
				log.Printf("orp dispute deal %s party %s skipped: %s", deal.ID, target.party, problem.Message)
				continue
			}
		}
		out = append(out, database.ORPInboxItem{OwnerID: target.owner, Message: raw})
	}
	return out
}

func removedDispute(dns string, deal database.ORPDeal, id, obligation string, now time.Time) []database.ORPInboxItem {
	return hostDispute(dns, deal, map[string]any{
		"action": "open", "dispute": id, "obligation": obligation, "claim": "removed_early",
		"statement": "The host looked twice and no longer finds the obligation.",
	}, now)
}

// advanceDisputes ends what a new fact settled, such as a proof or a
// confirmed payment, without waiting for the daily pass.
func (h *ORPHost) advanceDisputes(ctx context.Context, dns, dealID string) {
	deal, found, err := h.Entry.DB.GetORPDeal(ctx, dealID)
	if err != nil || !found || (deal.State != "disputed" && deal.State != "active") {
		return
	}
	w, err := h.loadDisputeWork(ctx, &deal, dns, h.now())
	if err == nil {
		err = w.expire(h.paidIn(ctx, dealID))
	}
	saved := false
	if err == nil {
		saved, err = h.saveDisputeWork(ctx, w)
	}
	if err != nil {
		log.Printf("orp dispute deal %s: %v", dealID, err)
	}
	if saved {
		h.spread(w, h.notifyOwner)
	}
}

func (h *ORPHost) paidIn(ctx context.Context, dealID string) func(string, time.Time) (bool, error) {
	return func(obligation string, since time.Time) (bool, error) {
		return h.Entry.DB.ORPObligationPaid(ctx, dealID, obligation, since)
	}
}

// spread tells the owners. notify sends one message to one owner.
func (h *ORPHost) spread(w *disputeWork, notify func(ctx context.Context, ownerID string, event map[string]any, text string)) {
	link := strings.TrimRight(h.Entry.BaseURL, "/") + "/owner/deals/" + w.deal.ID
	for _, item := range w.news {
		if ownerID := h.ownerOf(*w.deal, item.party); ownerID != "" {
			notify(context.Background(), ownerID,
				map[string]any{"type": "deal.dispute", "deal": w.deal.ID, "event": item.event}, item.text+" See "+link)
		}
	}
}

// dispute handles the dispute messages of a party (SPEC 15.2).
func (h *ORPHost) dispute(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	if msg.Body["action"] == "resolve" {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the host or its named resolver resolves a dispute."}), database.ORPEffect{})
		return
	}
	deal, party, ok := h.partyDeal(c, dns, msg, hash, ownerID)
	if !ok {
		return
	}
	if deal.State != "active" && deal.State != "disputed" {
		h.stateConflict(c, dns, msg, hash)
		return
	}
	ctx := c.Request.Context()
	accept, err := h.modeFor(c, ownerID, database.StepAccept)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	w, err := h.loadDisputeWork(ctx, &deal, dns, h.now())
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	committed := accept == database.ModeAuto
	if problem := w.act(party, msg.Body, committed); problem != nil {
		h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, *problem), database.ORPEffect{})
		return
	}
	change, err := w.change()
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	inbox := append(causedBy(h.dealInbox(dns, msg.ID, deal, w.now), party, nil), h.ownCopy(msg, ownerID)...)
	if told, ok := withoutSuggestion(msg, committed); ok {
		inbox = append(inbox, h.forwardInbox(told, deal)...)
	}
	if h.finishDeal(c, dns, msg, hash, party, deal, w.now, database.ORPEffect{Change: &change, Inbox: append(inbox, w.inbox...)}) {
		h.spread(w, h.notifyOwner)
	}
}

// repair looks at work the obligor says is back. A look that does not find it
// changes nothing, because the time to repair still runs.
func (h *ORPHost) repair(c *gin.Context, w *disputeWork, msg orp.Message, hash, party string, obligation map[string]any) {
	row := w.row(str(obligation["id"]))
	proofURL := str(msg.Body["proof_url"])
	if proofURL == "" {
		proofURL = str(row["url"])
	}
	method, fetchURL := proofMethod(obligation, proofURL)
	if method == "" {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(w.dns, msg, *conflict("Give the address of a page that Allagio can open.")), database.ORPEffect{})
		return
	}
	origin, _ := h.origin(c)
	verdict, checked := h.checkProof(c.Request.Context(), origin, *w.deal, obligation, w.terms, method, fetchURL, proofURL)
	if !checked || verdict.result != "verified" {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(w.dns, msg, *conflict("Allagio does not find the work on that page yet.")), database.ORPEffect{})
		return
	}
	row["url"], row["method"] = proofURL, method
	w.sawPresent(row, verdict.found)
	change, err := w.change()
	if err != nil {
		h.writeProblem(c, w.dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	inbox := append(causedBy(h.dealInbox(w.dns, msg.ID, *w.deal, w.now), party, nil), w.inbox...)
	if h.finishDeal(c, w.dns, msg, hash, party, *w.deal, w.now, database.ORPEffect{Change: &change, Inbox: inbox}) {
		h.spread(w, h.notifyOwner)
	}
}

// withoutSuggestion is what the other parties may read of a dispute message. A
// way out that still needs the owner's yes is left out. It returns false when
// nothing else was said.
func withoutSuggestion(msg orp.Message, committed bool) (orp.Message, bool) {
	if committed || str(msg.Body["remedy"]) == "" {
		return msg, true
	}
	msg.Body = maps.Clone(msg.Body)
	delete(msg.Body, "remedy")
	return msg, msg.Body["action"] != "respond" || msg.Body["statement"] != nil || msg.Body["evidence"] != nil
}

// ownCopy keeps the sender's message in the sender's own inbox.
func (h *ORPHost) ownCopy(msg orp.Message, ownerID string) []database.ORPInboxItem {
	raw, err := json.Marshal(msg)
	if err != nil || ownerID == "" {
		return nil
	}
	return []database.ORPInboxItem{{OwnerID: ownerID, Message: raw}}
}
