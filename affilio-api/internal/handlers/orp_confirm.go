package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// confirmWindow is how long the sponsor has to confirm (PT11). No answer is
// not a confirmation: the obligation stays claimed.
const confirmWindow = 7 * 24 * time.Hour

// startConfirmation sets the date to confirm by on work that was reported and
// that only the counterparty can vouch for (PT10). Reporting it again does not
// move the date.
func startConfirmation(raw json.RawMessage, obligation map[string]any, address string, now time.Time) (json.RawMessage, bool) {
	if !orp.ProofAllows(obligation, "attestation") {
		return raw, false
	}
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return raw, false
	}
	for _, row := range rows {
		if row["id"] != obligation["id"] || row["state"] != "claimed" || row["confirm_by"] != nil {
			continue
		}
		row["confirm_by"] = now.Add(confirmWindow).UTC().Format(time.RFC3339)
		if strings.HasPrefix(address, "https://") {
			row["url"] = address
		}
		next, err := json.Marshal(rows)
		return next, err == nil
	}
	return raw, false
}

// confirmers are the parties asked whether an obligation was done: whoever
// pays, or everyone else when nobody does.
func confirmers(deal database.ORPDeal, obligationID string) []string {
	obligor, ok := database.ObligationObligor(deal, obligationID)
	terms, err := decodeObject(deal.Terms)
	if !ok || err != nil {
		return nil
	}
	others := dealCounterparties(deal, obligor)
	var payers []string
	obligations, _ := terms["obligations"].([]any)
	for _, item := range obligations {
		obligation, _ := item.(map[string]any)
		if obligation["action"] != "pay" {
			continue
		}
		payer, _ := database.ObligationObligor(deal, str(obligation["id"]))
		if slices.Contains(others, payer) && !slices.Contains(payers, payer) {
			payers = append(payers, payer)
		}
	}
	if len(payers) > 0 {
		return payers
	}
	return others
}

func (h *ORPHost) askConfirmers(ctx context.Context, deal database.ORPDeal, obligationID string) {
	for _, party := range confirmers(deal, obligationID) {
		ownerID := h.ownerOf(deal, party)
		if ownerID == "" {
			continue
		}
		h.notifyOwner(ctx, ownerID,
			map[string]any{"type": "deal.confirm", "deal": deal.ID, "obligation": obligationID},
			fmt.Sprintf("The other side says it did its part of a deal (%s), where the public can't look. Did it? Answer at %s/owner/deals/%s", deal.ID, strings.TrimRight(h.Entry.BaseURL, "/"), deal.ID))
	}
}

// attest records what a counterparty says about an obligation, on the deal it
// is given. Work can be denied only after it was reported.
func attest(deal *database.ORPDeal, obligationID, party, result, receiptID string, now time.Time) (*orp.Problem, error) {
	if deal.State != "active" && deal.State != "disputed" {
		return conflict(wrongState), nil
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return nil, err
	}
	obligation := orp.ObligationMap(terms, obligationID)
	if obligation == nil {
		return &orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such obligation for this sender."}, nil
	}
	if obligor, _ := database.ObligationObligor(*deal, obligationID); obligor == party {
		return &orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "A receipt from the obligor about its own obligation is refused."}, nil
	}
	if !orp.ProofAllows(obligation, "attestation") {
		return &orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "The obligation does not accept attestation."}, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(deal.Obligations, &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row["id"] != obligationID {
			continue
		}
		if !answerable(row, result) {
			return conflict(wrongState), nil
		}
		delete(row, "unsettled")
		row["state"] = result
		row["receipt"] = receiptID
		row["method"] = "attestation"
		row["attester"] = party
		row["at"] = now.UTC().Format(time.RFC3339)
	}
	if deal.Obligations, err = json.Marshal(rows); err != nil {
		return nil, err
	}
	deal.UpdatedAt = now.UTC()
	return nil, nil
}

// answerable reports whether a counterparty's word can still change a row. A no
// can become a yes, never the other way round.
func answerable(row map[string]any, result string) bool {
	switch str(row["state"]) {
	case "claimed":
		return true
	case "", "pending":
		return result == "verified"
	case "failed":
		return result == "verified" && row["method"] == "attestation"
	}
	return false
}

// ownerConfirmation is work that waits for a counterparty to confirm it. Only
// whoever did it and whoever answers see it. Yours says the answer is this
// owner's to give.
type ownerConfirmation struct {
	Obligation string `json:"obligation"`
	By         string `json:"by"`
	Yours      bool   `json:"yours"`
}

func (h *ORPHost) ownerConfirmations(deal database.ORPDeal, ownerID string) []ownerConfirmation {
	if deal.State != "active" && deal.State != "disputed" {
		return nil
	}
	var rows []map[string]any
	if json.Unmarshal(deal.Obligations, &rows) != nil {
		return nil
	}
	var out []ownerConfirmation
	for _, row := range rows {
		id, by := str(row["id"]), str(row["confirm_by"])
		if by == "" || row["state"] != "claimed" || row["unsettled"] == true {
			continue
		}
		yours := h.confirmerFor(deal, id, ownerID) != ""
		obligor, _ := database.ObligationObligor(deal, id)
		if yours || h.ownerOf(deal, obligor) == ownerID {
			out = append(out, ownerConfirmation{Obligation: id, By: by, Yours: yours})
		}
	}
	return out
}

func (h *ORPHost) confirmerFor(deal database.ORPDeal, obligationID, ownerID string) string {
	for _, party := range confirmers(deal, obligationID) {
		if h.ownerOf(deal, party) == ownerID {
			return party
		}
	}
	return ""
}

// confirmObligation stores the signed-in owner's answer to "did it run?".
func (h *HostedHandler) confirmObligation(c *gin.Context) {
	var body struct {
		Obligation string `json:"obligation"`
		Ran        *bool  `json:"ran"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Obligation == "" || body.Ran == nil {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "message": "Give the obligation, and ran as true or false."})
		return
	}
	ctx := c.Request.Context()
	deal, found, err := h.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	var party string
	if !h.actForMember(c, func(ownerID string) (bool, error) {
		if found {
			party = h.Deals.confirmerFor(deal, body.Obligation, ownerID)
		}
		return party != "", nil
	}) {
		return
	}
	result := "failed"
	if *body.Ran {
		result = "verified"
	}
	if !wasReported(deal.Obligations, body.Obligation) {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "There is nothing to confirm here now."})
		return
	}
	now, before, receiptID := h.Deals.now(), deal.UpdatedAt, orp.NewMessageID()
	problem, err := attest(&deal, body.Obligation, party, result, receiptID, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if problem != nil {
		c.JSON(problem.Status, gin.H{"reason": problem.Code, "message": problem.Message})
		return
	}
	_, dns := h.Deals.origin(c)
	parties, version := dealProofParties(deal)
	receipt := map[string]any{"obligation": body.Obligation, "result": result, "method": "attestation", "at": now.UTC().Format(time.RFC3339)}
	inbox := append(causedBy(h.Deals.dealInbox(dns, "", deal, now), party, nil), receiptInbox(dns, party, "", deal.ID, version, parties, receipt, receiptID, now)...)
	saved, err := h.DB.SaveDeal(ctx, database.DealChange{Deal: deal, ReadAt: before, Inbox: inbox})
	switch {
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
	case !saved:
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "This deal has just changed. Load the page again."})
	default:
		h.Deals.advanceDisputes(ctx, dns, deal.ID)
		h.Deals.sweepPayouts(c, dns)
		h.OwnerDeal(c)
	}
}

func wasReported(raw json.RawMessage, obligationID string) bool {
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return false
	}
	return slices.ContainsFunc(rows, func(row map[string]any) bool {
		return row["id"] == obligationID && str(row["confirm_by"]) != ""
	})
}
