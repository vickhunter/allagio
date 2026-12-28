package handlers

import (
	"net/http"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// actSteps are the messages that count as a step of a deal, by type.
var actSteps = map[string]string{
	"offer": database.StepPropose, "counter": database.StepCounter, "accept": database.StepAccept, "decline": "decline",
	"execute": "execute", "revoke": database.StepRevoke, "leave": database.StepRevoke, "dispute": "dispute", "payout": database.StepPayout,
}

// agentAct is the step that an agent's message took alone (AP30). There is none
// when a person sent it or still has to answer.
func agentAct(c *gin.Context, msg orp.Message, dealID, ownerID string, reply []byte) *database.AgentAct {
	step := actSteps[msg.Type]
	if step == "" || dealID == "" || ownerID == "" || agentID(c) == "" || personSent(c) {
		return nil
	}
	doc, err := decodeObject(reply)
	if err != nil {
		return nil
	}
	deal, _ := doc["body"].(map[string]any)
	if waiting, _ := deal["waiting"].(map[string]any); waiting["party"] == msg.From && needsPerson(waiting) {
		return nil
	}
	return &database.AgentAct{
		OwnerID: ownerID, AgentID: agentID(c), Step: step, Kind: database.ActOnDeal, SubjectID: dealID, TermsHash: str(deal["terms_hash"]),
	}
}

type actView struct {
	ID       string     `json:"id"`
	OwnerID  string     `json:"owner_id"`
	Step     string     `json:"step"`
	Kind     string     `json:"kind"`
	Subject  string     `json:"subject"`
	Title    string     `json:"title"`
	At       time.Time  `json:"at"`
	UndoneAt *time.Time `json:"undone_at,omitempty"`
	Undoable bool       `json:"undoable"`
}

func (h *HostedHandler) ownerActs(c *gin.Context) {
	acts, err := h.DB.AgentActs(c.Request.Context(), ownerFrom(c).ID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	views := make([]actView, 0, len(acts))
	for _, act := range acts {
		views = append(views, actView{
			ID: act.ID, OwnerID: act.OwnerID, Step: act.Step, Kind: act.Kind, Subject: act.SubjectID, Title: act.Title,
			At: act.CreatedAt, UndoneAt: act.UndoneAt, Undoable: act.Undoable,
		})
	}
	c.JSON(http.StatusOK, gin.H{"acts": views})
}

var tooLateToUndo = orp.Problem{Status: http.StatusConflict, Message: "It’s too late to undo this. Something changed since you opened the page."}

// undoAct takes back what an agent did, as the owner's own step. Taking back an
// offer ends the talks about it.
func (h *HostedHandler) undoAct(c *gin.Context) {
	ctx := c.Request.Context()
	act, found, err := h.DB.AgentAct(ctx, ownerFrom(c).ID, c.Param("id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !h.actForMember(c, func(ownerID string) (bool, error) { return found && ownerID == act.OwnerID, nil }) {
		return
	}
	undone := false
	if act.Undoable {
		undone, err = h.takeBack(c, act)
	}
	if err == nil && undone {
		err = h.DB.MarkActUndone(ctx, act.ID)
	}
	switch {
	case err != nil:
		c.Status(http.StatusInternalServerError)
	case !undone:
		writeOwnerProblem(c, tooLateToUndo)
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func (h *HostedHandler) takeBack(c *gin.Context, act database.AgentAct) (bool, error) {
	ctx, now := c.Request.Context(), time.Now().UTC()
	switch act.Kind {
	case database.ActOnOffer:
		return h.DB.WithdrawORPOffer(ctx, act.OwnerID, act.SubjectID)
	case database.ActOnRequest:
		return h.DB.CloseRequest(ctx, act.OwnerID, act.SubjectID, now)
	case database.ActOnSpace:
		return h.DB.WithdrawORPSpace(ctx, act.OwnerID, act.SubjectID, now)
	}
	deal, found, err := h.DB.GetORPDeal(ctx, act.SubjectID)
	if err != nil || !found || deal.TermsHash != act.TermsHash {
		return false, err
	}
	answer := bufferAnswer(c, func(c *gin.Context) {
		h.Deals.sendAsOwner(c, deal, "decline", act.OwnerID, map[string]any{}, h.Deals.declineTerms(act.TermsHash))
	})
	c.Writer.Header().Del("Content-Type")
	return answer.status == http.StatusOK, nil
}

// ownerMonth is the money of this UTC month. Spent is the number that the
// monthly limit is compared with (AP29).
func (h *HostedHandler) ownerMonth(c *gin.Context) {
	ctx, ownerID := c.Request.Context(), ownerFrom(c).ID
	spent, err := h.DB.CommittedThisMonth(ctx, ownerID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	earned, err := h.DB.EarnedThisMonth(ctx, ownerID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"spent": moneyList(spent), "earned": moneyList(earned)})
}

func moneyList(totals []database.MonthMoney) []orp.Money {
	list := make([]orp.Money, 0, len(totals))
	for _, total := range totals {
		list = append(list, orp.Money{AmountMinor: total.AmountMinor, Currency: total.Currency})
	}
	return list
}
