package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"affilio-api/internal/chainpay"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// sweepPayouts is the settlement heartbeat. The host has no payout clock, so
// the sweep runs on activity: a recorded click, an inbox read, a payout
// answer. It advances holds past hold_until, mints payouts a verified
// obligation earns, applies the payer's settle step, and drops a payout
// record into both parties' inboxes at each state change.
func (h *ORPHost) sweepPayouts(c *gin.Context, dns string) {
	ctx := c.Request.Context()
	now := h.now()
	advanced, err := h.Entry.DB.AdvanceORPHolds(ctx, now)
	if err != nil {
		log.Printf("orp payout sweep: %v", err)
		return
	}
	for _, p := range advanced {
		h.settlePayout(ctx, dns, p, now)
	}
	if err := h.mintPayouts(ctx, dns, "", now); err != nil {
		log.Printf("orp payout sweep: %v", err)
	}
}

// A withdrawn pay obligation earns nothing from later proofs. Record what
// it already owes before the withdrawal or its owner approval request.
func (h *ORPHost) recordBeforeRevoke(c *gin.Context, dns string, msg orp.Message, now time.Time) bool {
	if err := h.mintPayouts(c.Request.Context(), dns, msg.Deal, now); err != nil {
		log.Printf("orp payout before revoke: %v", err)
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return false
	}
	return true
}

func (h *ORPHost) mintPayouts(ctx context.Context, dns, dealID string, now time.Time) error {
	deals, err := h.Entry.DB.ListORPPayoutDeals(ctx, dealID)
	if err != nil {
		return err
	}
	var mintErr error
	for _, deal := range deals {
		states := obligationStates(deal.States)
		verifiedAt := map[string]time.Time{}
		keepUntil := map[string]time.Time{}
		for _, row := range deal.States {
			id := str(row["id"])
			at, err := time.Parse(time.RFC3339, str(row["verified_at"]))
			if err != nil {
				at = now
			}
			verifiedAt[id] = at
			// A verified obligation still inside its keep rechecks holds the
			// money that depends on it until the final check passes (P6).
			if next, _ := row["next_check"].(string); next != "" {
				if until, err := time.Parse(time.RFC3339, str(row["keep_until"])); err == nil {
					keepUntil[id] = until
				}
			}
		}
		// An empty basis means every non-pay obligation.
		for _, ob := range deal.Obligations {
			if ob["action"] == "pay" {
				continue
			}
			id := str(ob["id"])
			if verifiedAt[id].After(verifiedAt[""]) {
				verifiedAt[""] = verifiedAt[id]
			}
			if keepUntil[id].After(keepUntil[""]) {
				keepUntil[""] = keepUntil[id]
			}
		}
		ownerOf := func(party string) string {
			switch party {
			case deal.OffererParty:
				return deal.OffererOwner
			case deal.AcceptorParty:
				return deal.AcceptorOwner
			}
			return ""
		}
		for _, plan := range orp.PlanPayouts(deal.Obligations, states, deal.OffererParty, deal.AcceptorParty) {
			payout := database.ORPPayout{
				ID:              orp.LocalID("po_"),
				DealID:          deal.ID,
				Obligation:      plan.Obligation,
				BasisObligation: plan.BasisObligation,
				PayerOwner:      ownerOf(plan.PayerParty),
				PayerParty:      plan.PayerParty,
				PayeeOwner:      ownerOf(plan.PayeeParty),
				PayeeParty:      plan.PayeeParty,
				AmountMinor:     plan.AmountMinor,
				Currency:        plan.Currency,
				Rail:            plan.Rail,
				Basis:           "receipt",
				State:           "payable",
			}
			if payout.PayerOwner == "" || payout.PayeeOwner == "" {
				continue
			}
			holdUntil := keepUntil[plan.BasisObligation]
			if until := verifiedAt[plan.BasisObligation].Add(plan.Hold); plan.Hold > 0 && until.After(now) && until.After(holdUntil) {
				holdUntil = until
			}
			if !holdUntil.IsZero() {
				payout.HoldUntil = &holdUntil
				payout.State = "held"
			}
			created, err := h.Entry.DB.MintORPPayout(ctx, payout)
			if err != nil {
				mintErr = err
				continue
			}
			if !created {
				continue
			}
			payout.CreatedAt = now
			if payout.State == "payable" {
				h.settlePayout(ctx, dns, payout, now)
			} else {
				insertPayoutRecords(ctx, h.Entry.DB, dns, payout, now)
			}
		}
	}
	return mintErr
}

// settlePayout applies the payer's settle step to a payable payout. auto
// releases it — the test rail moves nothing, so sent records the release.
// ask and off leave it payable for the owner to send on the dashboard.
func (h *ORPHost) settlePayout(ctx context.Context, dns string, p database.ORPPayout, now time.Time) {
	mode, err := h.dealMode(ctx, p.DealID, p.PayerOwner, database.StepPayout)
	if err != nil {
		log.Printf("orp payout settle mode: %v", err)
		mode = database.ModeAsk
	}
	// A chain rail is paid from the payer's own wallet: the host cannot
	// drive it, so the payout waits for the payer's ref.
	if mode != database.ModeAuto || chainpay.IsChainRail(p.Rail) {
		insertPayoutRecords(ctx, h.Entry.DB, dns, p, now)
		return
	}
	sent, ok, err := h.Entry.DB.SettleORPPayout(ctx, p.ID, now)
	if err != nil {
		log.Printf("orp payout settle: %v", err)
		return
	}
	if !ok {
		return
	}
	insertPayoutRecords(ctx, h.Entry.DB, dns, sent, now)
}

func insertPayoutRecords(ctx context.Context, db *database.DB, dns string, p database.ORPPayout, now time.Time) {
	ctx = context.WithoutCancel(ctx)
	view := payoutView(p)
	for _, target := range []struct {
		party string
		owner string
	}{{p.PayerParty, p.PayerOwner}, {p.PayeeParty, p.PayeeOwner}} {
		raw, err := json.Marshal(orp.PayoutRecord(dns, target.party, p.DealID, view, now))
		if err != nil {
			log.Printf("orp payout record: %v", err)
			return
		}
		if err := db.InsertORPInbox(ctx, target.owner, raw); err != nil {
			log.Printf("orp payout inbox: %v", err)
		}
	}
}

// payout is the payee's answer to a sent payout. confirm marks it paid;
// not_received keeps it sent so a dispute can still open by due.
func (h *ORPHost) payout(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	h.sweepPayouts(c, dns)
	payoutID, _ := msg.Body["payout"].(string)
	answer, _ := msg.Body["answer"].(string)
	p, found, err := h.Entry.DB.GetORPPayout(c.Request.Context(), payoutID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if !found || p.DealID != msg.Deal {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such payout for this sender."}), database.ORPEffect{})
		return
	}
	if msg.From != p.PayeeParty {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the payee answers a payout."}), database.ORPEffect{})
		return
	}
	if p.State != "sent" {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The payout is in the wrong state."}), database.ORPEffect{})
		return
	}
	now := h.now()
	updated, err := h.Entry.DB.AnswerORPPayout(c.Request.Context(), p.ID, p.Ref, answer, now)
	if errors.Is(err, database.ErrORPRefUsed) {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "This transaction already settles another payout."}), database.ORPEffect{})
		return
	}
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if len(updated) == 0 {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The payout is in the wrong state."}), database.ORPEffect{})
		return
	}
	for _, changed := range updated {
		insertPayoutRecords(c.Request.Context(), h.Entry.DB, dns, changed, now)
	}
	h.advanceDisputes(c.Request.Context(), dns, p.DealID)
	view := payoutView(updated[0])
	h.finish(c, msg, hash, http.StatusOK, orp.PayoutRecord(dns, msg.From, msg.Deal, view, now), database.ORPEffect{})
}

// payoutsSection lists deal payouts on the owner settings page. A payable
// payout waits for the payer's send and a sent one for the payee's answer.
func (h *HostedHandler) payoutsSection(c *gin.Context, o *database.Owner) (template.HTML, error) {
	wallets, err := h.walletsSection(c, o)
	if err != nil {
		return "", err
	}
	payouts, err := h.DB.ORPPayoutsForOwner(c.Request.Context(), o.ID)
	if err != nil {
		return "", err
	}
	if len(payouts) == 0 {
		return wallets, nil
	}
	var b strings.Builder
	b.WriteString(string(wallets))
	b.WriteString(`<section id="deal-payouts"><h2>Deal payouts</h2><p>Money your deals owe or owe you. ORP records the state; the rail moves the money.</p>`)
	for _, p := range payouts {
		b.WriteString(`<div class="deal"><h3><code>`)
		b.WriteString(template.HTMLEscapeString(p.ID))
		b.WriteString(`</code></h3><p>`)
		b.WriteString(template.HTMLEscapeString(formatMinor(p.AmountMinor, p.Currency)))
		b.WriteString(` · `)
		b.WriteString(template.HTMLEscapeString(p.Rail))
		b.WriteString(` · `)
		b.WriteString(template.HTMLEscapeString(p.State))
		if p.Ref != "" {
			b.WriteString(` · ref <code>`)
			b.WriteString(template.HTMLEscapeString(p.Ref))
			b.WriteString(`</code>`)
		}
		if p.ChainStatus != "" {
			b.WriteString(` · chain `)
			b.WriteString(template.HTMLEscapeString(p.ChainStatus))
			if p.ChainReason != "" {
				b.WriteString(` (`)
				b.WriteString(template.HTMLEscapeString(p.ChainReason))
				b.WriteString(`)`)
			}
		}
		chain := chainpay.IsChainRail(p.Rail)
		if p.State == "sent" && p.Answer == "not_received" {
			b.WriteString(` · the payee did not receive it`)
		}
		if p.AwaitsPayer() && p.PayerOwner == o.ID {
			if chain {
				payTo, err := payToFor(c.Request.Context(), h.DB, p)
				if err != nil {
					return "", err
				}
				if len(payTo) == 0 {
					b.WriteString(`</p><p class="caption">The payee has not set a wallet for this rail yet.`)
				}
				for _, item := range payTo {
					target, _ := item.(map[string]any)
					b.WriteString(`</p><p class="caption">Pay `)
					b.WriteString(template.HTMLEscapeString(formatMinor(p.AmountMinor, "USDC")))
					b.WriteString(` on `)
					b.WriteString(template.HTMLEscapeString(target["network"].(string)))
					b.WriteString(` to <code>`)
					b.WriteString(template.HTMLEscapeString(target["address"].(string)))
					b.WriteString(`</code>, then paste the transaction as <code>`)
					b.WriteString(template.HTMLEscapeString(target["ref"].(string)))
					b.WriteString(`</code>.`)
				}
			}
			b.WriteString(`</p><form method="post" action="/owner/orp-payouts/`)
			b.WriteString(template.HTMLEscapeString(p.ID))
			b.WriteString(`/sent"><input type="hidden" name="csrf" value="`)
			b.WriteString(template.HTMLEscapeString(o.CSRF))
			b.WriteString(`"><label>Transfer ref<input type="text" name="ref" maxlength="200"`)
			if chain {
				b.WriteString(` required placeholder="0x… transaction hash"`)
			} else {
				b.WriteString(` placeholder="optional"`)
			}
			b.WriteString(`></label><button>Mark sent</button></form><p>`)
		}
		if p.State == "sent" && p.PayeeOwner == o.ID {
			b.WriteString(`</p><p class="caption">Confirm only if this payer sent you this money for this deal.</p><form method="post" action="/owner/orp-payouts/`)
			b.WriteString(template.HTMLEscapeString(p.ID))
			b.WriteString(`/answer"><input type="hidden" name="csrf" value="`)
			b.WriteString(template.HTMLEscapeString(o.CSRF))
			b.WriteString(`"><input type="hidden" name="ref" value="`)
			b.WriteString(template.HTMLEscapeString(p.Ref))
			b.WriteString(`"><button name="answer" value="confirm">I received it</button><button name="answer" value="not_received">I did not receive it</button></form><p>`)
		}
		b.WriteString(`</p></div>`)
	}
	b.WriteString(`</section>`)
	return template.HTML(b.String()), nil
}

func formatMinor(minor int64, currency string) string {
	whole := minor / 100
	frac := minor % 100
	if frac == 0 {
		return itoa64(whole) + " " + currency
	}
	return itoa64(whole) + "." + twoDigits(frac) + " " + currency
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

func twoDigits(n int64) string {
	if n < 10 {
		return "0" + itoa64(n)
	}
	return itoa64(n)
}

// SendORPPayout is the payer's settle action from the settings page.
func (h *HostedHandler) SendORPPayout(c *gin.Context) {
	p, found, err := h.DB.GetORPPayout(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !found || p.PayerOwner != ownerFrom(c).ID || !p.AwaitsPayer() {
		c.Status(http.StatusNotFound)
		return
	}
	redirectPayout(c, h.sendPayout(c.Request.Context(), p, c.PostForm("ref")))
}

// AnswerORPPayout is the payee's answer to a sent payout from the settings
// page.
func (h *HostedHandler) AnswerORPPayout(c *gin.Context) {
	answer := c.PostForm("answer")
	if answer != "confirm" && answer != "not_received" {
		c.Status(http.StatusBadRequest)
		return
	}
	p, found, err := h.DB.GetORPPayout(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !found || p.PayeeOwner != ownerFrom(c).ID {
		c.Status(http.StatusNotFound)
		return
	}
	redirectPayout(c, h.answerPayout(c.Request.Context(), p, c.PostForm("ref"), answer))
}

func redirectPayout(c *gin.Context, problem *payoutProblem) {
	switch {
	case problem == nil:
		c.Redirect(http.StatusSeeOther, "/owner/settings")
	case problem.message == "":
		c.Status(problem.status)
	default:
		c.String(problem.status, problem.message)
	}
}

// payoutProblem is why a payout did not change. An empty message is a fault of
// the server.
type payoutProblem struct {
	status  int
	message string
}

// sendPayout records that the payer sent the money. The host moves none.
func (h *HostedHandler) sendPayout(ctx context.Context, p database.ORPPayout, ref string) *payoutProblem {
	ref = strings.TrimSpace(ref)
	if chainpay.IsChainRail(p.Rail) && ref == "" {
		return &payoutProblem{http.StatusBadRequest, "Give the transaction hash."}
	}
	chainTx, payTo, message, err := refProblem(ctx, h.DB, p, ref)
	if err != nil {
		return &payoutProblem{status: http.StatusInternalServerError}
	}
	if message != "" {
		return &payoutProblem{http.StatusBadRequest, message}
	}
	now := time.Now().UTC()
	var sent database.ORPPayout
	var ok bool
	if ref == "" {
		sent, ok, err = h.DB.SettleORPPayout(ctx, p.ID, now)
	} else {
		sent, ok, err = h.DB.RecordORPPayoutRef(ctx, p.ID, ref, chainTx, payTo, now)
	}
	if errors.Is(err, database.ErrORPRefUsed) {
		return &payoutProblem{http.StatusConflict, "This transaction already settles another payout."}
	}
	if err != nil {
		return &payoutProblem{status: http.StatusInternalServerError}
	}
	if !ok {
		return &payoutProblem{http.StatusConflict, "The payment has just changed. Load the page again."}
	}
	insertPayoutRecords(ctx, h.DB, h.host(), sent, now)
	checkChainPayout(ctx, h.DB, h.Chain, h.host(), sent, now)
	return nil
}

// answerPayout records whether the money reached the payee. ref is the one the
// payee saw.
func (h *HostedHandler) answerPayout(ctx context.Context, p database.ORPPayout, ref, answer string) *payoutProblem {
	now := time.Now().UTC()
	updated, err := h.DB.AnswerORPPayout(ctx, p.ID, ref, answer, now)
	if errors.Is(err, database.ErrORPRefUsed) {
		return &payoutProblem{http.StatusConflict, "This transaction already settles another payout."}
	}
	if err != nil {
		return &payoutProblem{status: http.StatusInternalServerError}
	}
	if len(updated) == 0 {
		return &payoutProblem{http.StatusConflict, "The payment has just changed. Load the page again."}
	}
	for _, changed := range updated {
		insertPayoutRecords(ctx, h.DB, h.host(), changed, now)
	}
	if h.Deals != nil {
		h.Deals.advanceDisputes(ctx, h.host(), p.DealID)
	}
	return nil
}

func obligationStates(rows []map[string]any) []orp.ObligationState {
	states := make([]orp.ObligationState, 0, len(rows))
	for _, row := range rows {
		states = append(states, orp.ObligationState{
			ID: str(row["id"]), State: str(row["state"]), Method: str(row["method"]), Attester: str(row["attester"]), TestFixture: row["test_fixture"] == true,
		})
	}
	return states
}
