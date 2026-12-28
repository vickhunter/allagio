package handlers

import (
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
	sideYou     = "you"
	sideThem    = "them"
	sideAllagio = "allagio"
)

// disputeView is one dispute as one party of the deal sees it. Can lists what
// that party may do now, and WaysOut what it may propose or agree to. Suggested
// is the way out that its own agent would like, if that needs its yes.
type disputeView struct {
	ID         string            `json:"id"`
	Obligation string            `json:"obligation"`
	OpenedBy   string            `json:"opened_by"`
	Claim      string            `json:"claim"`
	Notes      []disputeNoteView `json:"notes"`
	OpenedAt   time.Time         `json:"opened_at"`
	AnswerBy   *time.Time        `json:"answer_by,omitempty"`
	AnsweredAt *time.Time        `json:"answered_at,omitempty"`
	RepairBy   *time.Time        `json:"repair_by,omitempty"`
	EndsAt     time.Time         `json:"ends_at"`
	WayOut     string            `json:"way_out,omitempty"`
	Suggested  string            `json:"suggested,omitempty"`
	AgreedBy   []string          `json:"agreed_by"`
	EndedAt    *time.Time        `json:"ended_at,omitempty"`
	Outcome    string            `json:"outcome,omitempty"`
	Found      *bool             `json:"found,omitempty"`
	Reviews    []reviewView      `json:"reviews,omitempty"`
	Can        []string          `json:"can"`
	WaysOut    []string          `json:"ways_out"`
}

type disputeNoteView struct {
	By       string `json:"by"`
	At       string `json:"at"`
	Text     string `json:"text,omitempty"`
	Evidence []any  `json:"evidence,omitempty"`
}

type reviewView struct {
	AskedBy    string     `json:"asked_by"`
	Reason     string     `json:"reason"`
	AskedAt    time.Time  `json:"asked_at"`
	AnswerBy   time.Time  `json:"answer_by"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	Corrected  *bool      `json:"corrected,omitempty"`
	Answer     string     `json:"answer,omitempty"`
}

func (w *disputeWork) side(party, viewer string) string {
	switch party {
	case viewer:
		return sideYou
	case orp.HostParty(w.dns), "":
		return sideAllagio
	}
	return sideThem
}

func (w *disputeWork) view(viewer string, reviews []database.CheckReview) []disputeView {
	views := make([]disputeView, 0, len(w.disputes))
	for i := range w.disputes {
		d := &w.disputes[i]
		view := disputeView{
			ID: d.ID, Obligation: d.Obligation, OpenedBy: w.side(d.Opener, viewer), Claim: d.Claim, Notes: []disputeNoteView{},
			OpenedAt: d.OpenedAt, AnswerBy: d.AnswerBy, AnsweredAt: d.AnsweredAt, RepairBy: d.RepairBy, EndsAt: d.EndsAt,
			WayOut: d.WayOut, AgreedBy: []string{}, EndedAt: d.EndedAt, Outcome: d.Outcome, Found: d.Found, Can: []string{}, WaysOut: []string{},
		}
		for _, note := range d.Notes {
			if note.Suggests != "" {
				if note.Party == viewer && w.canAnswer(d) {
					view.Suggested = note.Suggests
				}
				continue
			}
			view.Notes = append(view.Notes, disputeNoteView{By: w.side(note.Party, viewer), At: note.At, Text: note.Text, Evidence: note.Evidence})
		}
		for _, party := range d.AgreedBy {
			view.AgreedBy = append(view.AgreedBy, w.side(party, viewer))
		}
		for _, r := range reviewsOf(d, reviews) {
			view.Reviews = append(view.Reviews, reviewView{
				AskedBy: w.side(r.AskedBy, viewer), Reason: r.Reason, AskedAt: r.AskedAt, AnswerBy: r.AnswerBy,
				AnsweredAt: r.AnsweredAt, Corrected: r.Corrected, Answer: r.Answer,
			})
		}
		if w.reviewable(d, reviews) {
			view.Can = append(view.Can, "review")
		}
		if w.canAnswer(d) {
			view.Can, view.WaysOut = append(view.Can, "respond"), w.waysOut(d)
			if d.EndedAt == nil && d.Opener == viewer && d.RepairBy == nil {
				view.Can = append(view.Can, "withdraw")
			}
		}
		views = append(views, view)
	}
	return views
}

// canAnswer reports whether the parties can still speak or agree about a
// dispute. One that was not settled stays open to an agreement (DS08).
func (w *disputeWork) canAnswer(d *database.ORPDispute) bool {
	if w.deal.State != "active" && w.deal.State != "disputed" {
		return false
	}
	return d.EndedAt == nil || d.Outcome == database.DisputeNotSettled && w.openOn(d.Obligation) == nil
}

// Disputes is GET /orp/deals/:id/disputes for a party on the deal.
func (h *ORPHost) Disputes(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !found || !h.onDealParty(party, deal) {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such deal for this sender."}, false)
		return
	}
	w, err := h.loadDisputeWork(c.Request.Context(), &deal, dns, h.now())
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	reviews, err := h.Entry.DB.DealReviews(c.Request.Context(), deal.ID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"deal": deal.ID, "disputes": w.view(party, reviews)}, false)
}

// ownerDisputes fills in the disputes of a deal for one owner. Claims lists what
// that owner may open a new dispute about, by obligation.
func (h *HostedHandler) ownerDisputes(ctx context.Context, deal *database.ORPDeal, view *ownerDeal) error {
	disputes, err := h.DB.ORPDisputes(ctx, deal.ID)
	if err != nil {
		return err
	}
	now := time.Now()
	if h.Deals != nil {
		now = h.Deals.now()
	}
	w, err := newDisputeWork(deal, disputes, h.host(), now)
	if err != nil {
		return err
	}
	if w.minted, err = h.DB.LastORPPayouts(ctx, deal.ID); err != nil {
		return err
	}
	party := orp.MemberParty(h.host(), view.OwnerID)
	view.Claims = w.openClaims(party)
	if len(disputes) == 0 {
		return nil
	}
	reviews, err := h.DB.DealReviews(ctx, deal.ID)
	if err != nil {
		return err
	}
	view.Disputes = w.view(party, reviews)
	return nil
}

func (w *disputeWork) openClaims(party string) map[string][]string {
	claims := map[string][]string{}
	for _, row := range w.rows {
		id := str(row["id"])
		for _, claim := range orp.DisputeClaims() {
			if w.refuseOpen(party, id, claim) == nil {
				claims[id] = append(claims[id], claim)
			}
		}
	}
	return claims
}

// openedFor limits an act to the member that the page was opened for.
func openedFor(c *gin.Context, ownerID string) bool {
	owner := c.Query("owner")
	return owner == "" || owner == ownerID
}

// ownDispute is a dispute message an owner writes on the site. It passes the
// same checks as one an agent sends.
func ownDispute(deal database.ORPDeal, party string, body map[string]any, now time.Time) (orp.Message, orp.Problem, bool) {
	_, version := dealProofParties(deal)
	return orp.ParseEnvelope(map[string]any{
		"orp": version, "type": "dispute", "id": orp.NewMessageID(), "ts": orp.Stamp(now), "from": party, "deal": deal.ID, "body": body,
	})
}

// disputeDeal does what the signed-in owner decides about a dispute. It counts
// as a person's word, so a way out needs no further yes from this side.
func (h *HostedHandler) disputeDeal(c *gin.Context) {
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)).Decode(&body); err != nil || body["action"] == "resolve" {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "message": "Give an action: open, respond or withdraw."})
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
	ownerID, now := ownerFrom(c).ID, h.Deals.now()
	_, dns := h.Deals.origin(c)
	party := orp.MemberParty(dns, ownerID)
	msg, problem, ok := ownDispute(deal, party, body, now)
	if !ok {
		c.JSON(problem.Status, gin.H{"reason": "invalid", "message": problem.Message, "field": problem.Field})
		return
	}
	w, err := h.Deals.loadDisputeWork(ctx, &deal, dns, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if problem := w.act(party, msg.Body, true); problem != nil {
		c.JSON(problem.Status, gin.H{"reason": problem.Code, "message": problem.Message, "field": problem.Field})
		return
	}
	w.inbox = slices.Concat(h.Deals.forwardInbox(msg, deal), h.Deals.ownCopy(msg, ownerID), w.inbox)
	saved, err := h.Deals.saveDisputeWork(ctx, w)
	switch {
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
	case !saved:
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "This deal has just changed. Load the page again."})
	default:
		h.Deals.spread(w, h.Deals.notifyOwner)
		h.OwnerDeal(c)
	}
}
