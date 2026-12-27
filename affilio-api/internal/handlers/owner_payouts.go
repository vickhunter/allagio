package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/chainpay"
)

// ownerPayout is one payment of a deal, as the side that pays or is paid sees
// it. PayTo is where a payment that needs a transaction goes.
type ownerPayout struct {
	ID               string     `json:"id"`
	Obligation       string     `json:"obligation"`
	State            string     `json:"state"`
	Amount           gin.H      `json:"amount"`
	Pays             bool       `json:"pays"`
	WaitsForYou      bool       `json:"waits_for_you"`
	Ref              string     `json:"ref,omitempty"`
	NotArrived       bool       `json:"not_arrived,omitempty"`
	HoldUntil        *time.Time `json:"hold_until,omitempty"`
	NeedsTransaction bool       `json:"needs_transaction,omitempty"`
	PayTo            []any      `json:"pay_to,omitempty"`
}

func (h *HostedHandler) ownerDealPayouts(ctx context.Context, dealID, ownerID string) ([]ownerPayout, error) {
	payouts, err := h.DB.ListORPDealPayouts(ctx, dealID)
	if err != nil {
		return nil, err
	}
	var out []ownerPayout
	for _, p := range payouts {
		pays := p.PayerOwner == ownerID
		if !pays && p.PayeeOwner != ownerID || p.State == "reversed" || p.State == "failed" {
			continue
		}
		view := ownerPayout{
			ID: p.ID, Obligation: p.Obligation, State: p.State, Amount: gin.H{"amount_minor": p.AmountMinor, "currency": p.Currency}, Pays: pays,
			WaitsForYou: pays && p.AwaitsPayer() || !pays && p.State == "sent",
			Ref:         p.Ref, NotArrived: p.State == "sent" && p.Answer == "not_received", NeedsTransaction: chainpay.IsChainRail(p.Rail),
		}
		if pays {
			if view.PayTo, err = payToFor(ctx, h.DB, p); err != nil {
				return nil, err
			}
		}
		if p.State == "held" {
			view.HoldUntil = p.HoldUntil
		}
		out = append(out, view)
	}
	return out, nil
}

// answerDealPayout stores what the signed-in owner says about a payment of
// this deal: the payer that it was sent, the payee whether it arrived.
func (h *HostedHandler) answerDealPayout(c *gin.Context) {
	var body struct {
		Answer string `json:"answer"`
		Ref    string `json:"ref"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Answer != "sent" && body.Answer != "confirm" && body.Answer != "not_received" {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "message": "Answer sent, confirm or not_received."})
		return
	}
	ctx := c.Request.Context()
	p, found, err := h.DB.GetORPPayout(ctx, c.Param("payout"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	answerer := p.PayeeOwner
	if body.Answer == "sent" {
		answerer = p.PayerOwner
	}
	if !h.actForMember(c, func(ownerID string) (bool, error) {
		return found && p.DealID == c.Param("id") && answerer == ownerID, nil
	}) {
		return
	}
	var problem *payoutProblem
	switch {
	case body.Answer != "sent":
		problem = h.answerPayout(ctx, p, body.Ref, body.Answer)
	case p.AwaitsPayer():
		problem = h.sendPayout(ctx, p, body.Ref)
	default:
		problem = &payoutProblem{http.StatusConflict, "This payment does not wait for you now."}
	}
	if problem != nil {
		reason := map[int]string{http.StatusBadRequest: "invalid", http.StatusConflict: "state_conflict"}[problem.status]
		if reason == "" {
			reason = "unavailable"
		}
		c.JSON(problem.status, gin.H{"reason": reason, "message": problem.message})
		return
	}
	h.OwnerDeal(c)
}
