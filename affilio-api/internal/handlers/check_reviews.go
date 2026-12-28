package handlers

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	reviewWindow = 30 * 24 * time.Hour
	reviewAnswer = 7 * 24 * time.Hour
)

// askReview asks a person at Allagio to look at a check again (DS12).
func (h *HostedHandler) askReview(c *gin.Context) {
	var body struct {
		Reason   string `json:"reason"`
		Evidence []any  `json:"evidence"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Reason) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "field": "reason", "message": "Say why the check is wrong."})
		return
	}
	ctx := c.Request.Context()
	deal, found, err := h.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !h.actForMember(c, func(ownerID string) (bool, error) {
		return found && openedFor(c, ownerID) && dealHasOwner(deal, ownerID), nil
	}) {
		return
	}
	_, dns := h.Deals.origin(c)
	now := h.Deals.now()
	party := orp.MemberParty(dns, ownerFrom(c).ID)
	message := map[string]any{"action": "respond", "statement": body.Reason}
	if len(body.Evidence) > 0 {
		message["evidence"] = body.Evidence
	}
	if _, problem, ok := ownDispute(deal, party, message, now); !ok {
		c.JSON(problem.Status, gin.H{"reason": "invalid", "message": problem.Message, "field": problem.Field})
		return
	}
	w, err := h.Deals.loadDisputeWork(ctx, &deal, dns, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	reviews, err := h.DB.DealReviews(ctx, deal.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	d := w.byID(c.Param("dispute"))
	if d == nil {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
		return
	}
	if !w.reviewable(d, reviews) {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "Only a check of the last 30 days can be looked at again, one time at a time."})
		return
	}
	if past := reviewsOf(d, reviews); len(past) > 0 && !hasNewEvidence(body.Evidence, past) {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "field": "evidence", "message": "This check was looked at again before. Give new evidence."})
		return
	}
	asked, err := h.DB.AskReview(ctx, database.CheckReview{
		ID: orp.LocalID("rev_"), DisputeID: d.ID, AskedBy: party, Reason: body.Reason, Evidence: body.Evidence,
		AskedAt: now.UTC(), AnswerBy: now.Add(reviewAnswer).UTC(),
	})
	switch {
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
	case !asked:
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "A person at Allagio is already looking at this check."})
	default:
		h.OwnerDeal(c)
	}
}

// reviewable reports whether a party can ask for a check to be looked at again.
func (w *disputeWork) reviewable(d *database.ORPDispute, reviews []database.CheckReview) bool {
	if d.Outcome != database.DisputeChecked || d.EndedAt.Add(reviewWindow).Before(w.now) {
		return false
	}
	return w.stands(d) && !slices.ContainsFunc(reviewsOf(d, reviews), func(r database.CheckReview) bool { return r.AnsweredAt == nil })
}

// stands reports whether the result of a check still decides the obligation.
func (w *disputeWork) stands(d *database.ORPDispute) bool {
	if d.Outcome != database.DisputeChecked || slices.ContainsFunc(w.disputes, func(other database.ORPDispute) bool {
		return other.Obligation == d.Obligation && other.Outcome == database.DisputeChecked && other.OpenedAt.After(d.OpenedAt)
	}) {
		return false
	}
	row := w.row(d.Obligation)
	if *d.Found {
		return row["state"] == "verified"
	}
	return row["state"] == "failed" || str(row["removed_at"]) != ""
}

func reviewsOf(d *database.ORPDispute, reviews []database.CheckReview) []database.CheckReview {
	var out []database.CheckReview
	for _, review := range reviews {
		if review.DisputeID == d.ID {
			out = append(out, review)
		}
	}
	return out
}

func hasNewEvidence(evidence []any, past []database.CheckReview) bool {
	seen := map[string]bool{}
	for _, review := range past {
		for _, item := range review.Evidence {
			doc, _ := item.(map[string]any)
			seen[str(doc["url"])] = true
		}
	}
	return slices.ContainsFunc(evidence, func(item any) bool {
		doc, _ := item.(map[string]any)
		return str(doc["url"]) != "" && !seen[str(doc["url"])]
	})
}

// CheckReviews is the operator's list of checks to look at again.
func (h *ORPHost) CheckReviews(c *gin.Context) {
	reviews, err := h.Entry.DB.OpenReviews(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	items := make([]gin.H, 0, len(reviews))
	for _, review := range reviews {
		item := gin.H{"review": review}
		deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), review.DealID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
			return
		}
		if w, err := h.loadDisputeWork(c.Request.Context(), &deal, h.hostName(c), h.now()); found && err == nil {
			if d := w.byID(review.DisputeID); d != nil {
				item["obligation"], item["found"], item["page"] = orp.ObligationMap(w.terms, d.Obligation), d.Found, w.row(d.Obligation)["url"]
			}
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"reviews": items})
}

// AnswerCheckReview stores what a person at Allagio decided about a check, and
// corrects the record when the check was wrong.
func (h *ORPHost) AnswerCheckReview(c *gin.Context) {
	var body struct {
		Wrong  *bool  `json:"wrong"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Wrong == nil || strings.TrimSpace(body.Reason) == "" || len([]rune(body.Reason)) > 2000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "give wrong as true or false, and the reason in at most 2000 characters"})
		return
	}
	ctx := c.Request.Context()
	review, found, err := h.Entry.DB.OpenReview(ctx, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "no such open review"})
		return
	}
	deal, found, err := h.Entry.DB.GetORPDeal(ctx, review.DealID)
	if err != nil || !found {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	w, err := h.loadDisputeWork(ctx, &deal, h.hostName(c), h.now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	review.AnsweredAt, review.Corrected, review.Answer = &w.now, body.Wrong, body.Reason
	verdict := "The check was right."
	if *body.Wrong {
		verdict = "The check was wrong, and the record is corrected."
		if !w.correct(review.DisputeID) {
			c.JSON(http.StatusConflict, gin.H{"error": "this part of the deal changed after the check"})
			return
		}
	}
	w.tell(w.others(""), "reviewed", "A person at Allagio looked at a check again. "+verdict)
	w.changed, w.review = true, &review
	saved, err := h.saveDisputeWork(ctx, w)
	switch {
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
	case !saved:
		c.JSON(http.StatusConflict, gin.H{"error": "the deal has just changed, try again"})
	default:
		h.spread(w, h.notifyOwner)
		c.JSON(http.StatusOK, gin.H{"review": review})
	}
}

// correct turns the result of a wrong check around. It returns false when the
// obligation moved on since.
func (w *disputeWork) correct(disputeID string) bool {
	d := w.byID(disputeID)
	if d == nil || !w.stands(d) {
		return false
	}
	there := !*d.Found
	d.Found = &there
	row := w.row(d.Obligation)
	if !there {
		row["state"], row["removed_at"], row["over"] = "failed", w.stamp(), true
		clearKeys(row, "next_check", "gone_since", "unread_since")
		row["receipt"] = w.receipt(row, "failed", "removed", map[string]any{})
		w.movePay(d.Obligation, "reversed", nil)
		return true
	}
	clearKeys(row, "removed_at", "over")
	if open := w.openOn(d.Obligation); open != nil && open.RepairBy != nil {
		return true
	}
	if row["state"] != "failed" {
		return true
	}
	if str(row["verified_at"]) == "" {
		w.firstProof(row)
	}
	row["state"], row["verified_at"] = "verified", w.stamp()
	w.bookNextLook(row)
	row["receipt"] = w.receipt(row, "verified", "", map[string]any{})
	w.revivePay(d.Obligation)
	return true
}
