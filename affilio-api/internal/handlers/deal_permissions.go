package handlers

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	agentIDKey     = "agent_id"
	personSentKey  = "deal_person_sent"
	envelopeKey    = "deal_envelope"
	partyPausedMsg = "That party is not taking this deal."
)

// commitment is what one owner's choices say about committing to exact terms.
type commitment struct {
	Off     bool
	Reasons []any
	Spend   *database.DealSpend
}

func (v commitment) needsPerson() bool {
	return len(v.Reasons) > 0
}

func (v commitment) overLimit() bool {
	return slices.Contains(v.Reasons, any("over_budget")) || slices.Contains(v.Reasons, any("over_threshold"))
}

// dealSide is one party of a two-party deal.
type dealSide struct {
	Party, OwnerID, AgentID, Role string
	Approved                      bool
	commitment
}

func agentID(c *gin.Context) string {
	return c.GetString(agentIDKey)
}

func personSent(c *gin.Context) bool {
	return c.GetBool(personSentKey)
}

func envelopeOf(c *gin.Context) json.RawMessage {
	value, _ := c.Get(envelopeKey)
	return rawJSON(value)
}

// seatSpend is what a signature adds to the month. The cap does not apply to
// a deal that a person signed.
func seatSpend(c *gin.Context, v commitment) []database.DealSpend {
	if v.Spend == nil {
		return nil
	}
	spend := *v.Spend
	if personSent(c) {
		spend.MonthCap = nil
	}
	return []database.DealSpend{spend}
}

func dealAgent(c *gin.Context, ownerID string) []database.ORPDealAgent {
	return []database.ORPDealAgent{{OwnerID: ownerID, AgentID: agentID(c)}}
}

// commitmentFor applies one owner's choices to exact terms. No reasons means
// the agent may commit its owner alone. A party without an owner here, such as
// a catalog offer or a member of another host, decides elsewhere.
func (h *ORPHost) commitmentFor(ctx context.Context, side dealSide, terms map[string]any) (commitment, error) {
	if side.OwnerID == "" {
		return commitment{}, nil
	}
	p, err := h.Entry.DB.LoadPermissions(ctx, side.OwnerID, side.AgentID)
	if err != nil || p.Foreign {
		return commitment{}, err
	}
	places := orp.Places(terms, side.Party, side.Role)
	v := commitment{Off: p.Modes.Accept == database.ModeOff || (places && p.Modes.PlacementPublish == database.ModeOff)}
	if !p.Claimed || p.Modes.Accept == database.ModeAsk || (places && p.Modes.PlacementPublish == database.ModeAsk) {
		v.Reasons = append(v.Reasons, "step_ask")
	}
	pays, earns := orp.MoneyFor(terms, side.Party, side.Role)
	total, fixed := pays.Fixed()
	if fixed {
		v.Spend = &database.DealSpend{
			OwnerID: side.OwnerID, AgentID: side.AgentID, Currency: total.Currency, AmountMinor: total.AmountMinor,
			MonthCap: p.Limits.MaxPerMonthMinor, CapAgentID: p.MonthAgentID,
		}
	}
	if !pays.None() {
		over := !fixed || total.Currency != p.Limits.Currency || (p.Limits.MaxPerDealMinor == nil && p.Limits.MaxPerMonthMinor == nil)
		if !over && p.Limits.MaxPerDealMinor != nil {
			over = total.AmountMinor > *p.Limits.MaxPerDealMinor
		}
		if !over && p.Limits.MaxPerMonthMinor != nil {
			spent, err := h.Entry.DB.SpentThisMonth(ctx, side.OwnerID, p.MonthAgentID, total.Currency)
			if err != nil {
				return commitment{}, err
			}
			over = spent+total.AmountMinor > *p.Limits.MaxPerMonthMinor
		}
		if over {
			v.Reasons = append(v.Reasons, "over_budget")
		}
	}
	if beyondThreshold(p.Limits, pays, earns) || (p.MixedCurrency && !(pays.None() && earns.None())) {
		v.Reasons = append(v.Reasons, "over_threshold")
	}
	return v, nil
}

func beyondThreshold(limits database.PermissionLimits, pays, earns orp.PartyMoney) bool {
	if limits.AskAboveMinor != nil && !pays.None() {
		total, fixed := pays.Fixed()
		if !fixed || total.Currency != limits.Currency || total.AmountMinor > *limits.AskAboveMinor {
			return true
		}
	}
	if limits.MinPriceMinor != nil && !earns.None() {
		total, fixed := earns.Fixed()
		return !fixed || total.Currency != limits.Currency || total.AmountMinor < *limits.MinPriceMinor
	}
	return false
}

// dealSides evaluates both parties of a 0.3 deal, the acceptor first. An
// owner's first slot trade always waits for the owner.
func (h *ORPHost) dealSides(ctx context.Context, deal database.ORPDeal, terms map[string]any, agents, approved map[string]string) ([]dealSide, error) {
	sides := []dealSide{
		{Party: deal.AcceptorParty, OwnerID: deal.AcceptorOwner, Role: "acceptor"},
		{Party: deal.OffererParty, OwnerID: deal.OffererOwner, Role: "offerer"},
	}
	_, slot, _, err := h.tradePlaces(ctx, deal, terms)
	if err != nil {
		return nil, err
	}
	for i := range sides {
		side := &sides[i]
		side.AgentID = agents[side.OwnerID]
		side.Approved = side.OwnerID != "" && approved[side.OwnerID] != ""
		v, err := h.commitmentFor(ctx, *side, terms)
		if err != nil {
			return nil, err
		}
		if slot != nil && !v.needsPerson() {
			traded, err := h.Entry.DB.HasTraded(ctx, side.OwnerID)
			if err != nil {
				return nil, err
			}
			if !traded {
				v.Reasons = append(v.Reasons, "step_ask")
			}
		}
		if side.Approved {
			// A yes to a standing offer leaves its deals to the agent. Any
			// other yes is the owner's own decision on this deal.
			v.Off = v.Off && approved[side.OwnerID] == database.StepList
			v.Reasons = nil
			if v.Spend != nil {
				v.Spend.MonthCap = nil
			}
		}
		side.commitment = v
	}
	return sides, nil
}

func (h *ORPHost) storedSides(ctx context.Context, deal database.ORPDeal, terms map[string]any, speaker *database.ORPDealAgent) ([]dealSide, error) {
	agents, err := h.Entry.DB.DealAgents(ctx, deal.ID)
	if err != nil {
		return nil, err
	}
	if speaker != nil {
		agents[speaker.OwnerID] = speaker.AgentID
	}
	approved, err := h.Entry.DB.OwnersWhoApproved(ctx, deal.ID, deal.TermsHash)
	if err != nil {
		return nil, err
	}
	return h.dealSides(ctx, deal, terms, agents, approved)
}

func undecidedSides(sides []dealSide) []dealSide {
	var out []dealSide
	for _, side := range sides {
		if side.needsPerson() {
			out = append(out, side)
		}
	}
	return out
}

// standingYes is what the maker of a standing offer approved in person.
func standingYes(offer database.ORPOffer) map[string]string {
	if !offer.OwnerApproved {
		return map[string]string{}
	}
	return map[string]string{offer.OwnerID: database.StepList}
}

// sidesWithout leaves out the side whose own person has just decided.
func sidesWithout(sides []dealSide, party string) []dealSide {
	return slices.DeleteFunc(slices.Clone(sides), func(side dealSide) bool { return side.Party == party })
}

func sideOf(sides []dealSide, party string) dealSide {
	for _, side := range sides {
		if side.Party == party {
			return side
		}
	}
	return dealSide{}
}

func dealSpend(sides []dealSide) []database.DealSpend {
	var out []database.DealSpend
	for _, side := range sides {
		if side.Spend != nil {
			out = append(out, *side.Spend)
		}
	}
	return out
}

// acceptWait names who the deal waits for once its terms are accepted. When
// both owners' choices allow the deal, only the claims note is left and either
// agent activates it.
func acceptWait(sides []dealSide, sender, origin string, now time.Time) map[string]any {
	if open := undecidedSides(sides); len(open) > 0 {
		return waitingOn(open[0].Party, "accept", holdReasons(open[0].Reasons), origin, now)
	}
	return waitingOn(sender, "accept", holdReasons(nil), origin, now)
}

func holdReasons(reasons []any) []any {
	return append(append([]any{}, reasons...), "claims_unchecked")
}

// needsPerson reports a wait only a signed-in owner can answer.
func needsPerson(waiting map[string]any) bool {
	for _, reason := range []string{"step_ask", "over_budget", "over_threshold"} {
		if reasonHas(waiting, reason) {
			return true
		}
	}
	return false
}

// undecided writes the refusal for a deal that a person still has to answer.
// It stores the question first when the owner's choices became stricter after
// the accept, so the approval link always leads to the right person.
func (h *ORPHost) undecided(c *gin.Context, dns, caller string, deal database.ORPDeal, waiting map[string]any, side dealSide) {
	if waiting["party"] != side.Party || !needsPerson(waiting) {
		origin, _ := h.origin(c)
		now := h.now()
		next := waitingOn(side.Party, "accept", holdReasons(side.Reasons), origin, now)
		moved, err := h.passDeal(c, dns, "", &deal, "awaiting", next, nil, now)
		if err != nil {
			h.writeProblem(c, dns, caller, "", internalProblem(), false)
			return
		}
		if !moved {
			h.writeProblem(c, dns, caller, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
			return
		}
		waiting = next
	}
	if caller != side.Party {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusForbidden, gin.H{"reason": "owner_approval", "message": "The other party's owner has to answer first."})
		return
	}
	origin, _ := h.origin(c)
	spendingApproval(c, origin, waiting)
}

func (h *ORPHost) passDeal(c *gin.Context, dns, by string, deal *database.ORPDeal, state string, waiting map[string]any, approval *database.DealApproval, now time.Time, notes ...database.ORPInboxItem) (bool, error) {
	expect := deal.Waiting
	raw, err := json.Marshal(waiting)
	if err != nil {
		return false, err
	}
	deal.State, deal.Waiting, deal.UpdatedAt = state, raw, now.UTC()
	inbox := h.dealInbox(dns, "", *deal, now)
	if by != "" {
		inbox = causedBy(inbox, by, nil)
	}
	moved, err := h.Entry.DB.PassORPDeal(c.Request.Context(), *deal, expect, approval, append(inbox, notes...))
	if moved {
		h.notifyWaiting(c, database.ORPEffect{UpdateDealID: deal.ID, UpdateWaiting: raw})
	}
	return moved, err
}

// holdNegotiation stops a proposal or a counter that the owner turned off or
// wants to see first. A held message is not shown to the other party.
func (h *ORPHost) holdNegotiation(c *gin.Context, dns string, msg orp.Message, hash, step string, held database.HeldMessage) bool {
	if personSent(c) {
		return false
	}
	p, err := h.Entry.DB.LoadPermissions(c.Request.Context(), held.OwnerID, held.AgentID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return true
	}
	if p.Foreign {
		return false
	}
	switch p.Modes.Get(step) {
	case database.ModeAuto:
		return false
	case database.ModeOff:
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("negotiate", "The owner has turned off this step, so this agent cannot negotiate.")), database.ORPEffect{})
		return true
	}
	held.ID, held.Party, held.Step = orp.LocalID("esc_"), msg.From, step
	// An id built from the terms names a question, not a message, so the agent
	// may ask it again after an answer.
	again := held.MessageID != ""
	if !again {
		held.MessageID = msg.ID
	}
	saved, created, err := h.Entry.DB.HoldMessage(c.Request.Context(), held, again)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return true
	}
	switch saved.Decision {
	case "":
	case database.HeldApproved:
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The owner already sent this message."}, false)
		return true
	default:
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "The owner did not send this message. Read the inbox for their note."}, false)
		return true
	}
	origin, _ := h.origin(c)
	waiting := waitingOn(msg.From, "negotiate", []any{"step_ask"}, origin, h.now())
	waiting["escalation"] = saved.ID
	if created {
		raw, _ := json.Marshal(waiting)
		h.notifyWaiting(c, database.ORPEffect{UpdateDealID: cmp.Or(held.DealID, saved.ID), UpdateWaiting: raw})
	}
	spendingApproval(c, origin, waiting)
	return true
}

func ownerSaidYes(c *gin.Context, ownerID, party, step, hash string) []database.DealApproval {
	if !personSent(c) {
		return nil
	}
	return []database.DealApproval{{OwnerID: ownerID, Party: party, Step: step, By: "owner", TermsHash: hash}}
}
