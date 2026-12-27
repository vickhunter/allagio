package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

func (h *ORPHost) approveHeldPage(c *gin.Context) {
	held, found, err := h.Entry.DB.GetHeldMessage(c.Request.Context(), c.Param("id"))
	if err != nil || !found || held.Decision != "" {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	terms, err := decodeObject(held.Terms)
	if err != nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	shown := rawJSON(map[string]any{"with": held.Counterparty, "terms": terms})
	warning, err := heldWarning(c.Request.Context(), h.Entry.DB, held)
	if err != nil {
		writeHTML(c, http.StatusInternalServerError, "unavailable")
		return
	}
	h.writeApprovalForm(c, held.OwnerID, terms, held.TermsHash, string(shown), warning)
}

// approveHeld sends a proposal or a counter its owner said yes to. The message
// keeps its id, so a second click returns the first answer.
func (h *ORPHost) approveHeld(c *gin.Context, dns, ownerID, id, termsHash string) {
	held, found, err := h.Entry.DB.GetHeldMessage(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !found || held.OwnerID != ownerID {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found", "message": "No such deal for this sender."})
		return
	}
	if held.Decision != "" {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "This question is already answered."})
		return
	}
	if termsHash != held.TermsHash {
		writeTermsChanged(c)
		return
	}
	stored, err := decodeObject(held.Message)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	c.Set(agentIDKey, held.AgentID)
	c.Set(personSentKey, true)
	if !h.sendHeld(c, dns, held, stored) || c.Writer.Status() != http.StatusOK {
		return
	}
	if _, err := h.Entry.DB.DecideHeldMessage(c.Request.Context(), held.ID, database.HeldApproved, nil); err != nil {
		_ = c.Error(err)
	}
}

func (h *ORPHost) sendHeld(c *gin.Context, dns string, held database.HeldMessage, stored map[string]any) bool {
	if offerID, _ := stored["offer"].(string); offerID != "" {
		changes, _ := stored["changes"].(map[string]any)
		h.sendBoardProposal(c, dns, held.OwnerID, offerID, changes, held.TermsHash)
		return true
	}
	msg, _, ok := orp.ParseEnvelope(stored)
	if !ok {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "This message can no longer be sent."})
		return false
	}
	c.Set(envelopeKey, stored)
	hash := orp.ContentHash(stored)
	if h.seen(c, dns, msg, hash) {
		return true
	}
	if held.Step == database.StepCounter {
		h.counter(c, dns, msg, hash, held.OwnerID, held.BaseTermsHash)
		return true
	}
	h.offer(c, dns, msg, hash, held.OwnerID)
	return true
}

// ownerNote tells the owner's own agent what its owner decided.
func (h *ORPHost) ownerNote(dns, ownerID, re, message string) []database.ORPInboxItem {
	doc := orp.ErrorDocument(dns, orp.MemberParty(dns, ownerID), re, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: message}, h.now())
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil
	}
	return []database.ORPInboxItem{{OwnerID: ownerID, Message: raw}}
}

// heldWarning is what an owner should know about their own part before a
// proposal or a counter goes out (DS15).
func heldWarning(ctx context.Context, db *database.DB, held database.HeldMessage) (string, error) {
	terms, err := decodeObject(held.Terms)
	if err != nil {
		return "", err
	}
	role := "offerer"
	if strings.HasPrefix(held.MessageID, "board:") {
		role = "acceptor"
	}
	if held.DealID != "" {
		deal, found, err := db.GetORPDeal(ctx, held.DealID)
		if err != nil || !found {
			return "", err
		}
		return orp.ConfirmWarning(terms, func(by string) bool { return performs(deal, by, held.Party) }), nil
	}
	return orp.ConfirmWarning(terms, func(by string) bool { return by == role || by == held.Party }), nil
}
