package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

const dealListSize = 100

const openTestDeals = 5

// Mount adds the test-mode deal routes. POST /orp stays the message endpoint.
func mountORPDeals(h *ORPHost, r gin.IRouter) {
	r.GET("/orp/inbox", h.Inbox)
	r.GET("/orp/deals", h.ListDeals)
	r.GET("/orp/deals/:id", h.Deal)
	r.GET("/orp/deals/:id/disputes", h.Disputes)
	r.POST("/orp/deals/:id/activate", h.Activate)
	mountORPOfferBoard(h, r)
	mountRequests(h, r)
	h.mountSpaces(r)
	mountSlots(h, r)
	r.GET("/orp/proof/:id", h.Proof)
	r.GET("/orp/proof/:id/test/:obligation", h.TestProof)
	r.GET("/orp/approve/:id", h.Approve)
	r.POST("/orp/approve/:id", h.ApprovePost)
	r.GET("/go/:token", h.Go)
	r.HEAD("/go/:token", h.Go)
}

// Inbox is GET /orp/inbox. The bearer is the joined agent.
func (h *ORPHost) Inbox(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	h.sweepPayouts(c, dns)
	h.sweepChainForOwner(c, dns, grant.OwnerID)
	after := int64(0)
	if raw := strings.TrimSpace(c.Query("after")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			h.writeProblem(c, dns, "", "", orp.Invalid("The inbox cursor is not valid.", ""), false)
			return
		}
		after = n
	}
	raw, next, err := h.Entry.DB.ListORPInbox(c.Request.Context(), grant.OwnerID, after, 100)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	if raw == nil {
		raw = []json.RawMessage{}
	}
	writeORP(c, http.StatusOK, map[string]any{"messages": raw, "next": strconv.FormatInt(next, 10)}, false)
}

// ListDeals is GET /orp/deals: the bearer's deals, latest change first.
func (h *ORPHost) ListDeals(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	deals, err := h.Entry.DB.ORPDealsByOwner(c.Request.Context(), grant.OwnerID, dealListSize)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	items := make([]gin.H, 0, len(deals))
	for _, deal := range deals {
		if !h.onDealParty(party, deal) {
			continue
		}
		items = append(items, gin.H{
			"deal": deal.ID, "state": deal.State, "title": titleOf(deal.Terms),
			"terms_hash": deal.TermsHash, "updated_at": orp.Stamp(deal.UpdatedAt),
		})
	}
	writeORP(c, http.StatusOK, gin.H{"deals": items}, false)
}

// Deal is GET /orp/deals/:id for a party on the deal.
func (h *ORPHost) Deal(c *gin.Context) {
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
	h.attachApprovals(c, &deal)
	doc, err := h.dealMessage(dns, party, "", deal, h.now())
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if len(deal.Parties) == 0 && deal.State != "proposed" && deal.State != "awaiting" {
		approval, err := h.Entry.DB.StandingApproval(c.Request.Context(), deal.ID, deal.TermsHash, "")
		if err != nil {
			h.writeProblem(c, dns, party, "", internalProblem(), false)
			return
		}
		if approval != nil {
			doc["ext"] = map[string]any{standingAuthorityExt: approval}
		}
	}
	writeORP(c, http.StatusOK, doc, false)
}

func (h *ORPHost) attachApprovals(c *gin.Context, deal *database.ORPDeal) {
	if deal == nil || len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		return
	}
	if h.Entry == nil || h.Entry.DB == nil {
		return
	}
	rows, err := h.Entry.DB.DealOwnerApprovals(c.Request.Context(), deal.ID)
	loaded, unavailable := approvalsFromQuery(rows, err)
	if unavailable {
		deal.ApprovalsUnavailable = true
		return
	}
	deal.WireApprovals = loaded
}

// approvalsFromQuery reports a failed approval read. The deal is still
// served. On ORP 0.4 the snapshot sets approvals_unavailable instead of
// dropping approved_by with no marker.
func approvalsFromQuery(rows []database.DealApproval, err error) ([]database.DealApproval, bool) {
	if err != nil {
		log.Printf("orp deal approvals unavailable: %v", err)
		return nil, true
	}
	return rows, false
}

// Proof is the public test page named by an execute proof_url.
func (h *ORPHost) Proof(c *gin.Context) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
	if err != nil || !found {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	var approvals []orp.Approval
	if doc, err := orp.DecodeMany(deal.Parties); err == nil {
		approvals = doc.Approvals
	}
	if h.Entry != nil && h.Entry.DB != nil {
		rows, err := h.Entry.DB.DealOwnerApprovals(c.Request.Context(), deal.ID)
		if err == nil {
			for _, row := range rows {
				approvals = append(approvals, orp.Approval{Party: row.Party, Step: row.Step, By: row.By})
			}
		}
	}
	writeHTML(c, http.StatusOK, orp.ProofPage(orp.DisclosureLabel(terms), deal.State, linkObligationVerified(deal.Obligations), approvals, proofObligations(deal.Obligations)))
}

// TestProof is the owner-only fixture for one obligation. It renders the
// elements a proof_url check looks for and says it is a test. Execute accepts
// this URL only when the deal title is TEST or starts with "TEST ".
func (h *ORPHost) TestProof(c *gin.Context) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
	if err != nil || !found {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	obligation := orp.ObligationMap(terms, c.Param("obligation"))
	if obligation == nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	switch h.fixtureAccess(c, deal) {
	case http.StatusUnauthorized:
		writeHTML(c, http.StatusUnauthorized, "unauthorized")
	case http.StatusNotFound:
		writeHTML(c, http.StatusNotFound, "not found")
	default:
		writeHTML(c, http.StatusOK, orp.TestFixturePage(fixtureInput(deal, obligation, terms)))
	}
}

// fixtureAccess is 200 when the bearer or the signed-in owner sits on the
// deal, 401 when no credential or a bad bearer is presented, and 404 when
// the credential is valid and belongs to someone else.
func (h *ORPHost) fixtureAccess(c *gin.Context, deal database.ORPDeal) int {
	if h.Entry != nil {
		grant, err := h.Entry.DealGrant(c)
		if err == nil && grant != nil && grant.OwnerID != "" {
			if dealHasOwner(deal, grant.OwnerID) {
				return http.StatusOK
			}
			return http.StatusNotFound
		}
		if err != nil && !errors.Is(err, errNoBearer) {
			return http.StatusUnauthorized
		}
	}
	owner, ok := h.signedInOwner(c)
	if !ok || owner == nil {
		return http.StatusUnauthorized
	}
	members, err := h.Entry.DB.AccountOwners(c.Request.Context(), owner.ID)
	if err != nil {
		return http.StatusInternalServerError
	}
	if slices.ContainsFunc(members, func(member database.Owner) bool { return dealHasOwner(deal, member.ID) }) {
		return http.StatusOK
	}
	return http.StatusNotFound
}

func proofObligations(raw json.RawMessage) []orp.ProofObligation {
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	out := make([]orp.ProofObligation, 0, len(rows))
	for _, row := range rows {
		id, _ := row["id"].(string)
		state, _ := row["state"].(string)
		if state == "" {
			state = "pending"
		}
		receipt, _ := row["receipt"].(string)
		pageURL, _ := row["url"].(string)
		out = append(out, orp.ProofObligation{ID: id, State: state, Receipt: receipt, URL: pageURL})
	}
	return out
}

// stripPrivateObligationFields keeps reputation metadata off the wire.
func stripPrivateObligationFields(value any) {
	rows, ok := value.([]any)
	if !ok {
		return
	}
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if ok {
			clearKeys(row, "test_fixture", "slot", "gone_since", "unread_since", "repaired", "removed_at", "over", "again_at", "unsettled",
				"confirm_by", "verified_at", "verified_by")
		}
	}
}

func linkObligationVerified(raw json.RawMessage) bool {
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return false
	}
	for _, row := range rows {
		receipt, _ := row["receipt"].(string)
		if row["state"] == "verified" && receipt != "" && row["method"] != "attestation" {
			return true
		}
	}
	return false
}

// Activate moves an accepted deal from awaiting to active.
// The caller is a party on the deal. The counterparty accept must already be
// stored, so neither the offerer nor the acceptor can activate before it.
// Any other state is state_conflict.
func (h *ORPHost) Activate(c *gin.Context) {
	origin, dns := h.origin(c)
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
	if len(deal.Parties) > 0 {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
		return
	}
	if h.serveStandingReplay(c, dns, party, grant, deal) {
		return
	}
	if deal.State != "awaiting" {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
		return
	}
	accepted, err := h.Entry.DB.ORPAcceptStored(c.Request.Context(), deal)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !accepted {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
		return
	}
	waiting, err := decodeObject(deal.Waiting)
	if err != nil && len(deal.Waiting) > 0 {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if waiting["step"] != "accept" && needsPerson(waiting) {
		writeOwnerApproval(c)
		return
	}
	own, err := h.Entry.DB.HoldsAnother(c.Request.Context(), grant.OwnerID, dealOwners(deal))
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if own {
		h.writeProblem(c, dns, party, "", ownDealProblem(), false)
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	sides, err := h.storedSides(c.Request.Context(), deal, terms, nil)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	for _, side := range sides {
		if side.Off {
			writeORP(c, http.StatusForbidden, h.errorDoc(dns, orp.Message{From: party}, stepOff("accept", "An owner on this deal has turned off this step.")), false)
			return
		}
	}
	var standing database.StandingCommit
	spending := false
	if open := undecidedSides(sides); len(open) > 0 {
		standing, spending, err = h.standingCommit(c, grant, deal, waiting, open)
		if err != nil {
			h.writeProblem(c, dns, party, "", internalProblem(), false)
			return
		}
		if !spending {
			h.undecided(c, dns, party, deal, waiting, open[0])
			return
		}
	}
	now := h.now()
	trade, problem, err := h.planTrade(c.Request.Context(), deal, terms, now)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if problem != nil {
		h.writeProblem(c, dns, party, "", *problem, false)
		return
	}
	state, obligations, err := pendingOutcome(deal)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	bound, err := bindMandates(deal.Bound, deal.OffererParty, deal.AcceptorParty, now)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	tracking := h.trackingDoc03(dns, deal, state)
	if len(tracking) > 0 {
		deal.Tracking = tracking
	}
	expectedWaiting := deal.Waiting
	deal.State = state
	deal.Waiting = nil
	deal.Bound = bound
	if len(obligations) > 0 {
		deal.Obligations = obligations
	}
	deal.UpdatedAt = now.UTC()
	activation := database.DealActivation{
		ID: deal.ID, State: state, Bound: bound, Obligations: obligations, Tracking: tracking, UpdatedAt: deal.UpdatedAt,
		Spend: dealSpend(sides), TermsHash: deal.TermsHash, ExpectWaiting: &expectedWaiting, Trade: trade,
	}
	doc, err := h.dealMessage(dns, party, "", deal, now)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	activation.Inbox = causedBy(h.dealInbox(dns, "", deal, now), party, nil)
	if spending {
		for i := range activation.Spend {
			activation.Spend[i].MonthCap = nil
		}
		err = h.Entry.DB.ActivateStandingORPDeal(c.Request.Context(), standing, activation)
		if errors.Is(err, database.ErrStandingApprovalRequired) {
			fresh, found, readErr := h.Entry.DB.GetORPDeal(c.Request.Context(), deal.ID)
			if readErr == nil && found && h.serveStandingReplay(c, dns, party, grant, fresh) {
				return
			}
			spendingApproval(c, origin, waiting)
			return
		}
		if errors.Is(err, database.ErrSlotTaken) {
			h.writeProblem(c, dns, party, "", *slotTaken, false)
			return
		}
		if err != nil {
			h.writeProblem(c, dns, party, "", internalProblem(), false)
			return
		}
		writeORPBytes(c, http.StatusOK, raw)
		return
	}
	changed, err := h.Entry.DB.ActivateORPDeal(c.Request.Context(), activation)
	if errors.Is(err, database.ErrSlotTaken) {
		h.writeProblem(c, dns, party, "", *slotTaken, false)
		return
	}
	if errors.Is(err, database.ErrORPState) {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The monthly limit was used up by another deal. Try again to ask the owner."}, false)
		return
	}
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !changed {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
		return
	}
	writeORPBytes(c, http.StatusOK, raw)
}

// Approve shows the terms. It never records an approval.
// The signed-in waiting owner sees the terms and a form, including a 0.3 deal
// whose parties column is null, and a proposal their agent wants to send.
// An agent bearer, a prefetch, and a signed-out visit are refused.
// Submitting the form is ApprovePost. The link of a listing has no deal to
// show, so it leads to the question in the owner's pages.
func (h *ORPHost) Approve(c *gin.Context) {
	setApproveFrameHeaders(c)
	if ask := c.Query("ask"); ask != "" {
		c.Redirect(http.StatusFound, orp.OwnerAskPath(c.Query("owner"), ask))
		return
	}
	deal, found, err := h.Entry.DB.GetORPDealByEscalation(c.Request.Context(), c.Param("id"))
	if err == nil && !found {
		h.approveHeldPage(c)
		return
	}
	if err != nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		writeHTML(c, http.StatusNotFound, "not found")
		return
	}
	page := orp.ApprovePage(orp.TermsTitle(terms), orp.DisclosureLabel(terms))
	if h.writeOwnerForm(c, deal, terms) {
		return
	}
	writeHTML(c, http.StatusOK, page)
}

// writeOwnerForm answers a wait that only the owner can decide.
// It returns false when the public page is the right response.
func (h *ORPHost) writeOwnerForm(c *gin.Context, deal database.ORPDeal, terms map[string]any) bool {
	waiting, err := decodeObject(deal.Waiting)
	if err != nil || waiting == nil {
		return false
	}
	party, _ := waiting["party"].(string)
	_, dns := h.origin(c)
	ownerID, ok := orp.OwnerFromParty(dns, party)
	if !ok {
		return false
	}
	if !needsPerson(waiting) {
		return false
	}
	if len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		ready, err := h.acceptReady(c, deal)
		if err != nil {
			writeHTML(c, http.StatusInternalServerError, "unavailable")
			return true
		}
		if !ready {
			return false
		}
	}
	warning, err := dealWarning(deal, party)
	if err != nil {
		writeHTML(c, http.StatusInternalServerError, "unavailable")
		return true
	}
	h.writeApprovalForm(c, ownerID, terms, deal.TermsHash, string(deal.Terms), warning)
	return true
}

func (h *ORPHost) writeApprovalForm(c *gin.Context, ownerID string, terms map[string]any, termsHash, rawTerms, warning string) {
	if purposePreview(c) {
		writePreview(c)
		return
	}
	if strings.TrimSpace(c.GetHeader("Authorization")) != "" {
		writeOwnerApproval(c)
		return
	}
	owner, signedIn := h.signedInOwner(c)
	if !signedIn {
		h.writeOwnerApprovalFor(c, ownerID)
		return
	}
	owner, err := h.memberOf(c, owner, ownerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if owner == nil {
		c.JSON(http.StatusForbidden, gin.H{
			"reason":  "forbidden",
			"message": "This approval link is for the waiting owner.",
		})
		return
	}
	writeHTML(c, http.StatusOK, orp.OwnerApprovePage(orp.TermsTitle(terms), orp.DisclosureLabel(terms), "/orp/approve/"+c.Param("id"), owner.CSRF, termsHash, rawTerms, warning))
}

// approveOwnerPost records approved_by owner. The caller has no agent bearer.
// A prefetch, a missing confirmation token, and the wrong owner do not record.
func (h *ORPHost) approveOwnerPost(c *gin.Context) {
	id := c.Param("id")
	ownerID, found, err := h.waitingOwner(c, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found", "message": "No such deal for this sender."})
		return
	}
	if ownerID == "" {
		c.JSON(http.StatusForbidden, gin.H{"reason": "forbidden", "message": "This page does not approve."})
		return
	}
	owner, signedIn := h.signedInOwner(c)
	if !signedIn {
		writeOwnerApproval(c)
		return
	}
	owner, err = h.memberOf(c, owner, ownerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if owner == nil {
		c.JSON(http.StatusForbidden, gin.H{
			"reason":  "forbidden",
			"message": "This approval link is for the waiting owner.",
		})
		return
	}
	if !ownerFormCSRF(c, h.Entry.BaseURL, owner.CSRF) {
		c.JSON(http.StatusForbidden, gin.H{
			"reason":  "forbidden",
			"message": "This form needs the owner's confirmation.",
		})
		return
	}
	h.approveAs(c, owner.ID, id, c.PostForm("terms_hash"))
}

// waitingOwner names the owner who has to answer one approval id. The owner is
// empty when the wait is not a question for a person.
func (h *ORPHost) waitingOwner(c *gin.Context, id string) (string, bool, error) {
	deal, found, err := h.Entry.DB.GetORPDealByEscalation(c.Request.Context(), id)
	if err != nil {
		return "", false, err
	}
	if !found {
		held, found, err := h.Entry.DB.GetHeldMessage(c.Request.Context(), id)
		if err != nil || !found || held.Decision != "" {
			return "", false, err
		}
		return held.OwnerID, true, nil
	}
	waiting, err := decodeObject(deal.Waiting)
	if err != nil || !needsPerson(waiting) {
		return "", true, err
	}
	party, _ := waiting["party"].(string)
	_, dns := h.origin(c)
	ownerID, _ := orp.OwnerFromParty(dns, party)
	return ownerID, true, nil
}

// approveAs records the yes of a signed-in owner to the exact terms they saw.
// The caller has checked the session and its confirmation token.
func (h *ORPHost) approveAs(c *gin.Context, ownerID, id, termsHash string) {
	_, dns := h.origin(c)
	deal, found, err := h.Entry.DB.GetORPDealByEscalation(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !found {
		h.approveHeld(c, dns, ownerID, id, termsHash)
		return
	}
	waiting, err := decodeObject(deal.Waiting)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	party, _ := waiting["party"].(string)
	if waitingOwner, ok := orp.OwnerFromParty(dns, party); !ok || waitingOwner != ownerID || !needsPerson(waiting) {
		c.JSON(http.StatusForbidden, gin.H{"reason": "forbidden", "message": "This approval link is for the waiting owner."})
		return
	}
	if termsHash != deal.TermsHash {
		writeTermsChanged(c)
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	step, _ := waiting["step"].(string)
	if step == "accept" || step == "list" {
		own, err := h.Entry.DB.HoldsAnother(c.Request.Context(), ownerID, dealOwners(deal))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		if own {
			c.JSON(http.StatusForbidden, gin.H{"reason": "own_deal", "message": ownDealMsg})
			return
		}
	}
	if len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		h.finishOwner03(c, dns, deal, terms, waiting, party)
		return
	}
	state, obligations, err := pendingOutcome(deal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	queued := queuedWait(&deal, waiting)
	expectHash, expectAt := deal.TermsHash, deal.UpdatedAt
	now := h.now()
	deal.State = state
	deal.Waiting = nil
	if len(obligations) > 0 {
		deal.Obligations = obligations
	}
	h.noteApproval(&deal, party, step, "owner")
	if state != "revoked" {
		deal.Waiting = queued
		h.signSeat(&deal, party, now)
		h.refreshMany(&deal, terms, now)
	}
	seat, _ := findSeat(mustMany(deal).Seats, party)
	agents, err := h.Entry.DB.DealAgents(c.Request.Context(), deal.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	own, err := h.commitmentFor(c.Request.Context(), dealSide{Party: party, OwnerID: ownerID, AgentID: agents[ownerID], Role: seat.Role}, terms)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	var spend []database.DealSpend
	if maker, _ := findSeat(mustMany(deal).Seats, deal.OffererParty); deal.OfferID != "" && step == "accept" && maker.ID != party && !maker.Signed {
		theirs, err := h.commitmentFor(c.Request.Context(), dealSide{Party: maker.ID, OwnerID: maker.Owner, AgentID: agents[maker.Owner], Role: maker.Role}, terms)
		switch {
		case err != nil:
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		case theirs.Off:
			c.JSON(http.StatusForbidden, gin.H{"reason": "step_off", "message": partyPausedMsg})
			return
		case theirs.needsPerson():
			h.holdMany(&deal, maker.ID, "accept", holdReasons(theirs.Reasons), now)
		default:
			h.signSeat(&deal, maker.ID, now)
			h.refreshMany(&deal, terms, now)
			spend = seatSpend(c, theirs)
		}
	}
	c.Set(personSentKey, true)
	msg := orp.Message{ORP: orp.Version04, Type: "accept", ID: orp.NewMessageID(), From: party}
	bodyHash := orp.ContentHash(map[string]any{"approve": id})
	if step != "share" && step != "revoke" {
		spend = append(spend, seatSpend(c, own)...)
	}
	h.publishMany(c, dns, msg, bodyHash, deal, expectHash, expectAt, spend...)
}

func writeTermsChanged(c *gin.Context) {
	c.JSON(http.StatusConflict, gin.H{"reason": "terms_mismatch", "message": "Reopen the approval page to review the current terms."})
}

// finishOwner03 records approved_by owner on a 0.3 deal. An accept binds the
// way Activate does once the other owner's choices allow the deal too;
// otherwise the question passes to that owner. Parties stays null.
func (h *ORPHost) finishOwner03(c *gin.Context, dns string, deal database.ORPDeal, terms, waiting map[string]any, party string) {
	ready, err := h.acceptReady(c, deal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !ready {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "The deal is in the wrong state."})
		return
	}
	now := h.now()
	state, obligations, err := pendingOutcome(deal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	step, _ := waiting["step"].(string)
	record := &database.DealApproval{OwnerID: ownerOf(party, dns), Party: party, Step: step, By: "owner", TermsHash: deal.TermsHash}
	var spend []database.DealSpend
	var trade *database.Trade
	if step == "accept" {
		planned, problem, err := h.planTrade(c.Request.Context(), deal, terms, now)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		if problem != nil {
			writeTradeProblem(c, problem)
			return
		}
		trade = planned
		agents, err := h.Entry.DB.DealAgents(c.Request.Context(), deal.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		approved, err := h.Entry.DB.OwnersWhoApproved(c.Request.Context(), deal.ID, deal.TermsHash)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		approved[record.OwnerID] = step
		sides, err := h.dealSides(c.Request.Context(), deal, terms, agents, approved)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
		for _, side := range sides {
			if side.Off && side.Party != party {
				c.JSON(http.StatusForbidden, gin.H{"reason": "step_off", "message": partyPausedMsg})
				return
			}
		}
		if open := undecidedSides(sides); len(open) > 0 {
			origin, _ := h.origin(c)
			moved, err := h.passDeal(c, dns, party, &deal, "awaiting", waitingOn(open[0].Party, "accept", holdReasons(open[0].Reasons), origin, now), record, now)
			h.writePassed(c, dns, party, deal, moved, err)
			return
		}
		spend = dealSpend(sides)
	}
	bound, err := bindMandates(deal.Bound, deal.OffererParty, deal.AcceptorParty, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	expectedWaiting := deal.Waiting
	deal.State = state
	deal.Waiting = nil
	deal.Bound = bound
	deal.Parties = nil
	if len(obligations) > 0 {
		deal.Obligations = obligations
	}
	deal.UpdatedAt = now.UTC()
	h.writeActive03(c, dns, party, deal, database.DealActivation{
		ID: deal.ID, State: state, Bound: bound, Obligations: obligations, UpdatedAt: deal.UpdatedAt,
		Approval: record, Spend: spend, TermsHash: deal.TermsHash, ExpectWaiting: &expectedWaiting, Trade: trade,
	})
}

// writePassed answers the owner whose decision moved the deal on without
// activating it.
func (h *ORPHost) writePassed(c *gin.Context, dns, viewer string, deal database.ORPDeal, moved bool, err error) {
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !moved {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "The deal is in the wrong state."})
		return
	}
	doc, err := h.dealMessage(dns, viewer, "", deal, deal.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	writeORP(c, http.StatusOK, doc, false)
}

// acceptReady is the Activate gate: the deal is awaiting and the accept is stored.
func (h *ORPHost) acceptReady(c *gin.Context, deal database.ORPDeal) (bool, error) {
	if deal.State != "awaiting" || deal.AcceptorParty == "" {
		return false, nil
	}
	return h.Entry.DB.ORPAcceptStored(c.Request.Context(), deal)
}

// trackingDoc03 mints the 0.3 tracked-link doc when a deal first reaches
// active. The column mirrors the tracking/clicks/link_receipts part of the
// 0.4 parties doc so one click pipeline serves both. An existing doc, a
// non-active state, or a 0.4 row returns nil — the column is left alone.
func (h *ORPHost) trackingDoc03(dns string, deal database.ORPDeal, state string) json.RawMessage {
	if state != "active" || len(deal.Parties) > 0 {
		return nil
	}
	var doc orp.Many
	if len(deal.Tracking) > 0 && string(deal.Tracking) != "null" {
		if err := json.Unmarshal(deal.Tracking, &doc); err == nil && len(doc.Tracking) > 0 {
			return nil
		}
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return nil
	}
	doc.Tracking = orp.MintTracking(h.publicOrigin(dns), deal.ID, terms, nil)
	if len(doc.Tracking) == 0 {
		return nil
	}
	raw, err := json.Marshal(map[string]any{"tracking": doc.Tracking})
	if err != nil {
		return nil
	}
	return raw
}

func (h *ORPHost) writeActive03(c *gin.Context, dns, viewer string, deal database.ORPDeal, activation database.DealActivation) {
	activation.Tracking = h.trackingDoc03(dns, deal, activation.State)
	if len(activation.Tracking) > 0 {
		deal.Tracking = activation.Tracking
	}
	doc, err := h.dealMessage(dns, viewer, "", deal, deal.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	activation.Inbox = causedBy(h.dealInbox(dns, "", deal, deal.UpdatedAt), viewer, nil)
	changed, err := h.Entry.DB.ActivateORPDeal(c.Request.Context(), activation)
	if errors.Is(err, database.ErrSlotTaken) {
		writeTradeProblem(c, slotTaken)
		return
	}
	if err != nil {
		if errors.Is(err, database.ErrORPState) {
			changed = false
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
	}
	if !changed {
		c.JSON(http.StatusConflict, gin.H{"reason": "state_conflict", "message": "The deal is in the wrong state."})
		return
	}
	writeORPBytes(c, http.StatusOK, raw)
}

func (h *ORPHost) offer(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	if msg.ORP == orp.Version04 {
		h.offer04(c, dns, msg, hash, ownerID)
		return
	}
	terms := msg.Body["terms"].(map[string]any)
	hashOfTerms := orp.TermsHash(terms)
	if given, _ := msg.Body["terms_hash"].(string); given != "" && given != hashOfTerms {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "terms_mismatch", Message: "terms_hash does not match the terms."}), database.ORPEffect{})
		return
	}
	if msg.To != "" {
		h.directedOffer(c, dns, msg, hash, ownerID, terms, hashOfTerms)
		return
	}
	mode, err := h.listMode(c, ownerID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if mode == database.ModeOff {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("list", "The owner has turned off this step, so this agent cannot list an offer.")), database.ORPEffect{})
		return
	}
	limit := openTestDeals
	if n, ok := wholeLimit(msg.Body["limit"]); ok {
		limit = n
	}
	now := h.now()
	offerID := orp.LocalID("ofr_")
	body := map[string]any{"id": offerID, "terms": terms, "terms_hash": hashOfTerms}
	if _, present := msg.Body["limit"]; present {
		body["limit"] = limit
	}
	if note, _ := msg.Body["note"].(string); note != "" {
		body["note"] = note
	}
	expiresAt := statedEnd(msg)
	if expiresAt != nil {
		body["expires"] = msg.Body["expires"]
	}
	// A new party has no saved row, so list is ask, which is what join
	// advertises. The offer waits and is not discoverable, and the maker is
	// not bound by mandate. A saved auto lists the offer.
	listed := mode == database.ModeAuto
	if !listed {
		origin, _ := h.origin(c)
		body["waiting"] = waitingOnListing(msg.From, ownerID, offerID, []any{"step_ask", "claims_unchecked"}, origin, now)
	}
	doc := orp.ListedOffer(dns, msg.From, msg.ID, body, now)
	termsRaw, err := json.Marshal(terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	docRaw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	h.finishRaw(c, msg, hash, http.StatusOK, docRaw, database.ORPEffect{
		Offer: &database.ORPOffer{
			ID: offerID, OwnerID: ownerID, Party: msg.From, Terms: termsRaw,
			TermsHash: hashOfTerms, Limit: limit, CreatedAt: now.UTC(), Listed: listed, ExpiresAt: expiresAt,
			AgentID: agentID(c),
		},
		Inbox: []database.ORPInboxItem{{OwnerID: ownerID, Message: docRaw}},
	})
}

// statedEnd is the date an offer or a proposal gives for its end, if any.
func statedEnd(msg orp.Message) *time.Time {
	expires, _ := msg.Body["expires"].(string)
	at, err := time.Parse(time.RFC3339, expires)
	if err != nil {
		return nil
	}
	return &at
}

func (h *ORPHost) directedOffer(c *gin.Context, dns string, msg orp.Message, hash, ownerID string, terms map[string]any, hashOfTerms string) {
	acceptorOwner, ok := orp.OwnerFromParty(dns, msg.To)
	if !ok || acceptorOwner == ownerID {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such party for this sender."}), database.ORPEffect{})
		return
	}
	exists, err := h.Entry.DB.OwnerExists(c.Request.Context(), acceptorOwner)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if !exists {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such party for this sender."}), database.ORPEffect{})
		return
	}
	if h.refuseOwnDeal(c, dns, msg, hash, ownerID, acceptorOwner) {
		return
	}
	requestID := answeredRequest(c)
	if requestID != "" {
		request, found, err := h.Entry.DB.ShownRequest(c.Request.Context(), requestID, h.now())
		if err != nil {
			h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
			return
		}
		if !found || request.Party != msg.To {
			h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, noRequestProblem), database.ORPEffect{})
			return
		}
	}
	own, err := h.commitmentFor(c.Request.Context(), dealSide{Party: msg.From, OwnerID: ownerID, AgentID: agentID(c), Role: "offerer"}, terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if own.Off && !personSent(c) {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("negotiate", "The owner has turned off this kind of deal, so this agent cannot offer it.")), database.ORPEffect{})
		return
	}
	other, err := h.commitmentFor(c.Request.Context(), dealSide{Party: msg.To, OwnerID: acceptorOwner, Role: "acceptor"}, terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if other.Off {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: partyPausedMsg}), database.ORPEffect{})
		return
	}
	if h.holdNegotiation(c, dns, msg, hash, database.StepPropose, database.HeldMessage{
		OwnerID: ownerID, AgentID: agentID(c), Counterparty: msg.To, Message: envelopeOf(c), Terms: rawJSON(terms), TermsHash: hashOfTerms,
	}) {
		return
	}
	if h.refuseRoom(c, dns, msg, hash, ownerID, acceptorOwner) {
		return
	}
	now := h.now()
	origin, _ := h.origin(c)
	waiting := waitingOn(msg.To, "accept", holdReasons(other.Reasons), origin, now)
	var bound []any
	if !own.needsPerson() || personSent(c) {
		bound = []any{mandate(msg.From, now)}
	}
	deal := newTestDeal("", ownerID, acceptorOwner, msg.From, msg.To, terms, hashOfTerms, waiting, bound, now)
	deal.RequestID, deal.ExpiresAt = requestID, statedEnd(msg)
	// SPEC opens a directed offer as proposed. awaiting starts when the
	// counterparty accept is stored, so the offerer cannot activate alone.
	deal.State = "proposed"
	h.commitDeal(c, dns, msg, hash, deal, now, database.ORPEffect{
		Agents: dealAgent(c, ownerID), Approvals: ownerSaidYes(c, ownerID, msg.From, "negotiate", hashOfTerms),
	})
}

func (h *ORPHost) accept(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	if msg.ORP == orp.Version04 && h.accept04(c, dns, msg, hash, ownerID) {
		return
	}
	if msg.Deal != "" {
		h.acceptDeal(c, dns, msg, hash, ownerID)
		return
	}
	offerID, _ := msg.Body["offer"].(string)
	given, _ := msg.Body["terms_hash"].(string)
	offer, found, err := h.Entry.DB.GetORPOffer(c.Request.Context(), offerID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	var terms map[string]any
	var termsHash, offererParty, offererOwner string
	var offeredAt time.Time
	if found {
		terms, err = decodeObject(offer.Terms)
		if err != nil {
			h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
			return
		}
		termsHash = offer.TermsHash
		offererParty = offer.Party
		offererOwner = offer.OwnerID
		offeredAt = offer.CreatedAt
	} else {
		terms, termsHash, offererParty, found, err = h.catalogTerms(c, dns, offerID)
		if err != nil {
			h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
			return
		}
		if !found {
			h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such offer for this sender."}), database.ORPEffect{})
			return
		}
		offeredAt = h.now()
	}
	if given != termsHash {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "terms_mismatch", Message: "terms_hash does not match the terms."}), database.ORPEffect{})
		return
	}
	if offererParty == msg.From {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "A party cannot accept its own offer."}), database.ORPEffect{})
		return
	}
	if h.refuseOwnDeal(c, dns, msg, hash, ownerID, offererOwner) {
		return
	}
	deal := newTestDeal(offerID, offererOwner, ownerID, offererParty, msg.From, terms, termsHash, nil, nil, h.now())
	agents := map[string]string{ownerID: agentID(c)}
	approved := map[string]string{}
	if offererOwner != "" {
		agents[offererOwner], approved = offer.AgentID, standingYes(offer)
	}
	sides, err := h.dealSides(c.Request.Context(), deal, terms, agents, approved)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if h.refuseOff(c, dns, msg, hash, sides) || h.refuseTrade(c, dns, msg, hash, deal, terms) {
		return
	}
	if existing, ok, err := h.Entry.DB.OpenORPDealForOffer(c.Request.Context(), offerID, ownerID); err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	} else if ok {
		_ = existing
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "This party already has a deal for this offer."}), database.ORPEffect{})
		return
	}
	if h.refuseRoom(c, dns, msg, hash, offererOwner, ownerID) {
		return
	}
	now := h.now()
	origin, _ := h.origin(c)
	deal.Waiting = rawJSON(acceptWait(sides, msg.From, origin, now))
	if !sideOf(sides, offererParty).needsPerson() {
		deal.Bound = rawJSON([]any{mandate(offererParty, offeredAt)})
	}
	effect := database.ORPEffect{Agents: append(dealAgent(c, ownerID), database.ORPDealAgent{OwnerID: offererOwner, AgentID: offer.AgentID})}
	if approved[offererOwner] != "" {
		effect.Approvals = []database.DealApproval{{OwnerID: offererOwner, Party: offererParty, Step: "list", By: "owner", TermsHash: termsHash}}
	}
	h.commitDeal(c, dns, msg, hash, deal, now, effect)
}

// refuseOff answers an accept that an owner's choices rule out.
func (h *ORPHost) refuseOff(c *gin.Context, dns string, msg orp.Message, hash string, sides []dealSide) bool {
	for _, side := range sides {
		if !side.Off {
			continue
		}
		problem := orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: partyPausedMsg}
		if side.Party == msg.From {
			if personSent(c) {
				continue
			}
			problem = stepOff("accept", "The owner has turned off this kind of deal, so this agent cannot accept it.")
		}
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, problem), database.ORPEffect{})
		return true
	}
	return false
}

// refuseTrade answers an accept of a slot trade that this host could not run.
func (h *ORPHost) refuseTrade(c *gin.Context, dns string, msg orp.Message, hash string, deal database.ORPDeal, terms map[string]any) bool {
	_, problem, err := h.planTrade(c.Request.Context(), deal, terms, h.now())
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return true
	}
	if problem != nil {
		h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, *problem), database.ORPEffect{})
		return true
	}
	return false
}

func (h *ORPHost) acceptDeal(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), msg.Deal)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	party := orp.MemberParty(dns, ownerID)
	if !found || (deal.OffererParty != party && deal.AcceptorParty != party) {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such deal for this sender."}), database.ORPEffect{})
		return
	}
	given, _ := msg.Body["terms_hash"].(string)
	if given != deal.TermsHash {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "terms_mismatch", Message: "terms_hash does not match the terms."}), database.ORPEffect{})
		return
	}
	if deal.ProposalExpired || (deal.State != "awaiting" && deal.State != "proposed") {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}), database.ORPEffect{})
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if h.refuseOwnDeal(c, dns, msg, hash, ownerID, dealOwners(deal)...) {
		return
	}
	sides, err := h.storedSides(c.Request.Context(), deal, terms, &database.ORPDealAgent{OwnerID: ownerID, AgentID: agentID(c)})
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if h.refuseOff(c, dns, msg, hash, sides) || h.refuseTrade(c, dns, msg, hash, deal, terms) {
		return
	}
	if personSent(c) {
		sides = sidesWithout(sides, party)
	}
	now := h.now()
	effect := database.ORPEffect{}
	// Only the counterparty accept of a proposed deal stores awaiting.
	// The offerer's own accept leaves the row proposed. After a counter the
	// wait flips to the other party, so the accept must come from waiting.party.
	if deal.State == "proposed" {
		waitingParty := deal.AcceptorParty
		asked, err := decodeObject(deal.Waiting)
		if err == nil {
			if p, _ := asked["party"].(string); p != "" {
				waitingParty = p
			}
		}
		if party != waitingParty {
			h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}), database.ORPEffect{})
			return
		}
		deal.State = "awaiting"
		deal.UpdatedAt = now.UTC()
		effect.UpdateDealID = deal.ID
		effect.UpdateState = "awaiting"
		effect.UpdateFrom = []string{"proposed"}
		effect.AnswerProposal = true
		effect.ReserveOfferID = deal.OfferID
		effect.ExpectTermsHash = given
		effect.ExpectWaiting = deal.Waiting
		effect.UpdatedAt = deal.UpdatedAt
		origin, _ := h.origin(c)
		waiting := acceptWait(sides, party, origin, now)
		if rounds, ok := asked["rounds"]; ok {
			waiting["rounds"] = rounds
		}
		deal.Waiting = rawJSON(waiting)
		effect.UpdateWaiting = deal.Waiting
		if waiting["party"] != party {
			effect.Approvals = ownerSaidYes(c, ownerID, party, "accept", given)
		}
	}
	doc, err := h.dealMessage(dns, party, msg.ID, deal, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	effect.Inbox = causedBy(h.dealInbox(dns, msg.ID, deal, now), party, nil)
	h.finishRaw(c, msg, hash, http.StatusOK, raw, effect)
}

// counter replaces the terms of a proposed deal. Either party may counter;
// each counter flips the accept wait to the other party, stores the new
// terms_hash (a stale accept then fails terms_mismatch), and counts a round —
// the host caps a deal at 20 rounds per the spec. Many-party deals are out of
// scope: 0.4 amendments go through their own flow.
func (h *ORPHost) counter(c *gin.Context, dns string, msg orp.Message, hash, ownerID, base string) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), msg.Deal)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	party := orp.MemberParty(dns, ownerID)
	if !found || (deal.OffererParty != party && deal.AcceptorParty != party) {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such deal for this sender."}), database.ORPEffect{})
		return
	}
	if len(deal.Parties) > 0 {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "A many-party deal is amended, not countered."}), database.ORPEffect{})
		return
	}
	if deal.State != "proposed" || deal.ProposalExpired {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "Only a proposed deal can be countered."}), database.ORPEffect{})
		return
	}
	if base == "" && deal.OfferID != "" {
		h.finish(c, msg, hash, http.StatusBadRequest, h.errorDoc(dns, msg, orp.Invalid("base_terms_hash is required for a board deal.", "")), database.ORPEffect{})
		return
	}
	if base == "" {
		base = deal.TermsHash
	}
	if base != deal.TermsHash {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "terms_mismatch", Message: "base_terms_hash does not match the current terms."}), database.ORPEffect{})
		return
	}
	expectedWaiting := deal.Waiting
	terms, ok := msg.Body["terms"].(map[string]any)
	if !ok {
		h.finish(c, msg, hash, http.StatusBadRequest, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusBadRequest, Code: "bad_request", Message: "terms is required."}), database.ORPEffect{})
		return
	}
	if problem, bad := orp.CheckTerms(terms, "/body/terms"); bad {
		problem.Status = http.StatusBadRequest
		h.finish(c, msg, hash, http.StatusBadRequest, h.errorDoc(dns, msg, problem), database.ORPEffect{})
		return
	}
	hashOfTerms := orp.TermsHash(terms)
	if given, _ := msg.Body["terms_hash"].(string); given != "" && given != hashOfTerms {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "terms_mismatch", Message: "terms_hash does not match the terms."}), database.ORPEffect{})
		return
	}
	rounds := 0
	if waiting, err := decodeObject(deal.Waiting); err == nil {
		if n, ok := wholeLimit(waiting["rounds"]); ok {
			rounds = n
		}
	}
	if rounds >= 20 {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is out of negotiation rounds."}), database.ORPEffect{})
		return
	}
	role, other, otherOwner, otherRole := "offerer", deal.AcceptorParty, deal.AcceptorOwner, "acceptor"
	if party == deal.AcceptorParty {
		role, other, otherOwner, otherRole = "acceptor", deal.OffererParty, deal.OffererOwner, "offerer"
	}
	own, err := h.commitmentFor(c.Request.Context(), dealSide{Party: party, OwnerID: ownerID, AgentID: agentID(c), Role: role}, terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if own.Off && !personSent(c) {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("negotiate", "The owner has turned off this kind of deal, so this agent cannot offer it.")), database.ORPEffect{})
		return
	}
	agents, err := h.Entry.DB.DealAgents(c.Request.Context(), deal.ID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	theirs, err := h.commitmentFor(c.Request.Context(), dealSide{Party: other, OwnerID: otherOwner, AgentID: agents[otherOwner], Role: otherRole}, terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if h.holdNegotiation(c, dns, msg, hash, database.StepCounter, database.HeldMessage{
		OwnerID: ownerID, AgentID: agentID(c), DealID: deal.ID, Counterparty: other, Message: envelopeOf(c),
		MessageID: strings.Join([]string{"counter", deal.ID, base, hashOfTerms}, ":"),
		Terms:     rawJSON(terms), TermsHash: hashOfTerms, BaseTermsHash: base,
	}) {
		return
	}
	now := h.now()
	origin, _ := h.origin(c)
	waiting := waitingOn(other, "accept", holdReasons(theirs.Reasons), origin, now)
	waiting["rounds"] = rounds + 1
	waitingRaw, err := json.Marshal(waiting)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	termsRaw, err := json.Marshal(terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	deal.Terms = termsRaw
	deal.TermsHash = hashOfTerms
	deal.Waiting = waitingRaw
	deal.Bound = nil
	deal.Obligations, _ = json.Marshal(orp.PendingObligations(terms))
	deal.UpdatedAt = now.UTC()
	doc, err := h.dealMessage(dns, party, msg.ID, deal, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	h.finishRaw(c, msg, hash, http.StatusOK, raw, database.ORPEffect{
		UpdateDealID:     deal.ID,
		UpdateState:      "proposed",
		AnswerProposal:   true,
		UpdateFrom:       []string{"proposed"},
		UpdateWaiting:    waitingRaw,
		UpdateTerms:      termsRaw,
		UpdateTermsHash:  hashOfTerms,
		ExpectTermsHash:  base,
		ExpectWaiting:    expectedWaiting,
		ResetObligations: deal.Obligations,
		UpdatedAt:        deal.UpdatedAt,
		Inbox:            causedBy(h.dealInbox(dns, msg.ID, deal, now), party, msg.Body["note"]),
		Approvals:        ownerSaidYes(c, ownerID, party, "negotiate", hashOfTerms),
	})
}

func (h *ORPHost) execute(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), msg.Deal)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	party := orp.MemberParty(dns, ownerID)
	if !found || !h.onDealParty(party, deal) {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such deal for this sender."}), database.ORPEffect{})
		return
	}
	// Execute is a claim. Verification is a receipt, and only a running deal
	// can be claimed. awaiting (step_ask, claims_unchecked) stays untouched.
	if deal.State != "active" && deal.State != "disputed" {
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}), database.ORPEffect{})
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	obligationID, _ := msg.Body["obligation"].(string)
	obligation := orp.ObligationMap(terms, obligationID)
	if obligation == nil {
		h.finish(c, msg, hash, http.StatusNotFound, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such obligation for this sender."}), database.ORPEffect{})
		return
	}
	role, _ := obligation["by"].(string)
	var obligor string
	if len(deal.Parties) > 0 {
		obligor = obligorBy(deal, role)
	} else if role == "offerer" {
		obligor = deal.OffererParty
	} else {
		obligor = deal.AcceptorParty
	}
	if obligor != party {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the obligor may claim this obligation."}), database.ORPEffect{})
		return
	}
	if obligation["action"] == "pay" {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "This testing host does not settle money."}), database.ORPEffect{})
		return
	}
	mode, err := h.placementMode(c, ownerID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if obligation["action"] == "place" && mode == database.ModeOff && !personSent(c) {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("execute", "The owner has turned off placement publish, so this agent cannot claim a placement.")), database.ORPEffect{})
		return
	}
	if obligation["action"] == "share" && !personSent(c) {
		share, err := h.modeFor(c, ownerID, database.StepShare)
		if err != nil {
			h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
			return
		}
		if share == database.ModeOff {
			h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, stepOff("share", "The owner has turned off data sharing, so this agent cannot claim a share.")), database.ORPEffect{})
			return
		}
		if share == database.ModeAsk && deal.State == "disputed" {
			h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, *conflict("Your owner has to say yes to this, and can only be asked once the dispute in this deal has ended.")), database.ORPEffect{})
			return
		}
		if share == database.ModeAsk {
			now := h.now()
			origin, _ := h.origin(c)
			waiting := waitingOn(party, "share", []any{"step_ask"}, origin, now)
			waiting["obligation"] = obligationID
			h.holdDeal(c, dns, msg, hash, party, deal, waiting, []string{"active"}, now)
			return
		}
	}
	trade, err := h.Entry.DB.GetTrade(c.Request.Context(), deal.ID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if trade != nil {
		if problem := wrongProofPage(trade, obligationID, str(msg.Body["proof_url"])); problem != nil {
			h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, *problem), database.ORPEffect{})
			return
		}
	}
	now := h.now()
	w, err := h.loadDisputeWork(c.Request.Context(), &deal, dns, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	switch row := w.row(obligationID); {
	case row["state"] == "revoked", row["state"] == "failed" && row["over"] == true:
		h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, *conflict("This part of the deal is over.")), database.ORPEffect{})
		return
	case row["state"] == "failed" && w.openOn(obligationID) != nil && w.openOn(obligationID).RepairBy != nil:
		h.repair(c, w, msg, hash, party, obligation)
		if trade != nil {
			h.liftPause(c.Request.Context(), deal.ID)
		}
		return
	}
	obligations, err := markClaimed(deal.Obligations, obligationID)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	var receipts []database.ORPInboxItem
	if proofURL, _ := msg.Body["proof_url"].(string); proofURL != "" {
		var rows []map[string]any
		if err := json.Unmarshal(obligations, &rows); err == nil {
			origin, _ := h.origin(c)
			next, body, receiptID := h.verifyProof(c.Request.Context(), origin, deal, obligation, terms, proofURL, obligor, rows, now)
			if next != nil {
				obligations = next
				parties, version := dealProofParties(deal)
				receipts = receiptInbox(dns, orp.HostParty(dns), msg.ID, deal.ID, version, parties, body, receiptID, now)
			}
		}
	}
	asked := false
	if trade == nil {
		obligations, asked = startConfirmation(obligations, obligation, str(msg.Body["proof_url"]), now)
	}
	prior := deal.UpdatedAt
	deal.Obligations = obligations
	deal.UpdatedAt = now.UTC()
	doc, err := h.dealMessage(dns, party, msg.ID, deal, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	saved := h.finishRaw(c, msg, hash, http.StatusOK, raw, database.ORPEffect{
		UpdateDealID:      deal.ID,
		UpdateObligations: obligations,
		ExpectUpdatedAt:   prior,
		UpdatedAt:         now.UTC(),
		Inbox:             append(causedBy(h.dealInbox(dns, msg.ID, deal, now), msg.From, msg.Body["note"]), receipts...),
	})
	if saved && asked {
		h.askConfirmers(c.Request.Context(), deal, obligationID)
	}
	if saved {
		h.advanceDisputes(c.Request.Context(), dns, deal.ID)
	}
	if trade != nil {
		h.liftPause(c.Request.Context(), deal.ID)
	}
}

func (h *ORPHost) commitDeal(c *gin.Context, dns string, msg orp.Message, hash string, deal database.ORPDeal, now time.Time, effect database.ORPEffect) {
	doc, err := h.dealMessage(dns, msg.From, msg.ID, deal, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	effect.Deal, effect.DealID = &deal, deal.ID
	effect.Inbox = causedBy(h.dealInbox(dns, msg.ID, deal, now), msg.From, msg.Body["note"])
	saved, err := h.store(c, msg, hash, http.StatusOK, raw, effect)
	if err != nil {
		if errors.Is(err, database.ErrORPState) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The board offer changed. Read it again before proposing terms."}, false)
			return
		}
		if errors.Is(err, database.ErrORPOfferFull) {
			h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "This offer has opened all its deals."}), database.ORPEffect{})
			return
		}
		if isUnique(err) {
			message := "This party already has a deal for this offer."
			if deal.RequestID != "" {
				message = "This party already has an open answer to this request. Change it with a counter, or withdraw it first."
			}
			h.finish(c, msg, hash, http.StatusConflict, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: message}), database.ORPEffect{})
			return
		}
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	writeORPBytes(c, saved.Status, saved.Reply)
}

// searchPoolSize is how many of the newest listed offers, and of the newest
// listed spaces, one search reads before ranking.
const searchPoolSize = 200

// offerListings returns the listed standing offers the request allows.
func (h *ORPHost) offerListings(c *gin.Context, req orp.SuggestRequest) ([]orp.Listing, error) {
	if h.Entry == nil || h.Entry.DB == nil {
		return nil, errors.New("no database")
	}
	offers, err := h.Entry.DB.ListORPOffers(c.Request.Context(), searchPoolSize)
	if err != nil {
		return nil, err
	}
	listings := []orp.Listing{}
	for _, offer := range offers {
		terms, err := decodeObject(offer.Terms)
		if err != nil || orp.OfferExpired(terms, h.now()) {
			continue
		}
		if kind, _ := terms["kind"].(string); !req.Allows(kind) {
			continue
		}
		listings = append(listings, orp.OfferListing(offer.ID, offer.Party, offer.TermsHash, terms))
	}
	return listings, nil
}

func (h *ORPHost) catalogTerms(c *gin.Context, dns, id string) (map[string]any, string, string, bool, error) {
	rows, err := h.candidates(c)
	if err != nil {
		return nil, "", "", false, err
	}
	for _, row := range rows {
		if row.ID != id {
			continue
		}
		terms, hash, ok := orp.CatalogTerms(row)
		if !ok {
			return nil, "", "", false, nil
		}
		return terms, hash, orp.CatalogParty(dns, row.Source, row.ID), true, nil
	}
	return nil, "", "", false, nil
}

func (h *ORPHost) refuseRoom(c *gin.Context, dns string, msg orp.Message, hash string, owners ...string) bool {
	blocked, problem := h.roomFor(c, owners...)
	if !blocked {
		return false
	}
	if problem.Code == "internal" {
		h.writeProblem(c, dns, msg.From, msg.ID, problem, false)
		return true
	}
	h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, problem), database.ORPEffect{})
	return true
}

func (h *ORPHost) roomFor(c *gin.Context, owners ...string) (bool, orp.Problem) {
	seen := map[string]bool{}
	for _, ownerID := range owners {
		if ownerID == "" || seen[ownerID] {
			continue
		}
		seen[ownerID] = true
		n, err := h.Entry.DB.CountOpenORPDeals(c.Request.Context(), ownerID)
		if err != nil {
			return true, internalProblem()
		}
		if n >= openTestDeals {
			return true, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "This party is limited to 5 open test deals."}
		}
	}
	return false, orp.Problem{}
}

func (h *ORPHost) placementMode(c *gin.Context, ownerID string) (string, error) {
	return h.modeFor(c, ownerID, database.StepPlacementPublish)
}

// listMode is the list step. An owner who never publishes lists nothing.
func (h *ORPHost) listMode(c *gin.Context, ownerID string) (string, error) {
	publish, err := h.placementMode(c, ownerID)
	if err != nil || publish == database.ModeOff {
		return publish, err
	}
	return h.modeFor(c, ownerID, database.StepList)
}

func (h *ORPHost) modeFor(c *gin.Context, ownerID, step string) (string, error) {
	if h.Entry == nil || h.Entry.DB == nil || ownerID == "" {
		return database.ModeAsk, nil
	}
	p, err := h.Entry.DB.LoadPermissions(c.Request.Context(), ownerID, agentID(c))
	if err != nil {
		return "", err
	}
	return p.Modes.Get(step), nil
}

// dealMode is the step mode for the agent that speaks for this owner on a deal.
func (h *ORPHost) dealMode(ctx context.Context, dealID, ownerID, step string) (string, error) {
	if ownerID == "" {
		return database.ModeAsk, nil
	}
	agents, err := h.Entry.DB.DealAgents(ctx, dealID)
	if err != nil {
		return "", err
	}
	p, err := h.Entry.DB.LoadPermissions(ctx, ownerID, agents[ownerID])
	return p.Modes.Get(step), err
}

func (h *ORPHost) hostName(c *gin.Context) string {
	_, dns := h.origin(c)
	return dns
}

// holdDeal stores the message as a held ask: the deal drops to awaiting with a
// waiting marker naming the step. The pending action lands on approval —
// Activate for an agent bearer, ApprovePost for the owner form.
func (h *ORPHost) holdDeal(c *gin.Context, dns string, msg orp.Message, hash, party string, deal database.ORPDeal, waiting map[string]any, from []string, now time.Time) {
	raw, err := json.Marshal(waiting)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	deal.State = "awaiting"
	deal.Waiting = raw
	deal.UpdatedAt = now.UTC()
	h.finishDeal(c, dns, msg, hash, party, deal, now, database.ORPEffect{
		UpdateDealID: deal.ID, UpdateState: "awaiting", UpdateFrom: from,
		UpdateWaiting: raw, UpdatedAt: deal.UpdatedAt,
	})
}

// pendingOutcome resolves a held ask on an awaiting deal. A share wait marks
// its obligation claimed and returns active; a revoke wait lands its scope —
// the deal scope ends it, an obligation scope revokes that row and returns
// active. Any other wait returns active untouched.
func pendingOutcome(deal database.ORPDeal) (string, json.RawMessage, error) {
	if len(deal.Waiting) == 0 || string(deal.Waiting) == "null" {
		return "active", nil, nil
	}
	waiting, err := decodeObject(deal.Waiting)
	if err != nil {
		return "", nil, err
	}
	step, _ := waiting["step"].(string)
	obligationID, _ := waiting["obligation"].(string)
	switch {
	case step == "share" && obligationID != "":
		rows, err := markClaimed(deal.Obligations, obligationID)
		if err != nil {
			return "", nil, err
		}
		return "active", rows, nil
	case step == "revoke" && obligationID != "":
		rows, err := markObligation(deal.Obligations, obligationID, "revoked")
		if err != nil {
			return "", nil, err
		}
		return "active", rows, nil
	case step == "revoke":
		return "revoked", nil, nil
	}
	return "active", nil, nil
}

const dealsNotAllowedMessage = "This app may not make deals. Ask the person who owns the account to connect it again and allow deals."

var dealsNotAllowed = orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: dealsNotAllowedMessage}

func (h *ORPHost) bearer(c *gin.Context, dns string) (*database.AgentGrant, bool) {
	grant, err := h.Entry.DealGrant(c)
	if errors.Is(err, database.ErrDealsScope) {
		h.writeProblem(c, dns, "", "", dealsNotAllowed, false)
		return nil, false
	}
	if err != nil {
		h.writeProblem(c, dns, "", "", orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "No credential or a bad credential."}, false)
		return nil, false
	}
	c.Set(agentIDKey, grant.ID)
	return grant, true
}

func (h *ORPHost) seen(c *gin.Context, dns string, msg orp.Message, hash string) bool {
	saved, found, err := h.Entry.DB.LookupORPMessage(c.Request.Context(), msg.From, msg.ID, hash)
	if errors.Is(err, database.ErrORPReplay) {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "replay", Message: "This message id was already used with different content."}, false)
		return true
	}
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return true
	}
	if found {
		writeORPBytes(c, saved.Status, saved.Reply)
		return true
	}
	return false
}

func (h *ORPHost) finish(c *gin.Context, msg orp.Message, hash string, status int, doc any, effect database.ORPEffect) {
	raw, err := json.Marshal(doc)
	if err != nil {
		_, dns := h.origin(c)
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	h.finishRaw(c, msg, hash, status, raw, effect)
}

func (h *ORPHost) finishRaw(c *gin.Context, msg orp.Message, hash string, status int, raw []byte, effect database.ORPEffect) bool {
	saved, err := h.store(c, msg, hash, status, raw, effect)
	if err != nil {
		_, dns := h.origin(c)
		if errors.Is(err, database.ErrORPReplay) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "replay", Message: "This message id was already used with different content."}, false)
			return false
		}
		if errors.Is(err, database.ErrORPState) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The deal is in the wrong state."}, false)
			return false
		}
		if errors.Is(err, database.ErrORPOfferFull) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "This offer has opened all its deals."}, false)
			return false
		}
		if errors.Is(err, database.ErrORPNotObligor) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the obligor may revoke this obligation."}, false)
			return false
		}
		if errors.Is(err, database.ErrORPMsgChain) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusConflict, Code: "chain_broken", Message: "prev is not the hash of the sender's previous message in the deal."}, false)
			return false
		}
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return false
	}
	writeORPBytes(c, saved.Status, saved.Reply)
	return true
}

func (h *ORPHost) store(c *gin.Context, msg orp.Message, hash string, status int, raw []byte, effect database.ORPEffect) (database.ORPSaved, error) {
	if msg.Deal != "" && effect.MsgChain == nil {
		effect.MsgChain = &database.ORPMsgChain{Deal: msg.Deal, Party: msg.From, Prev: msg.Prev, Hash: hash}
	}
	if effect.DealID == "" {
		effect.DealID = msg.Deal
	}
	if status == http.StatusOK && effect.Agents == nil && msg.Deal != "" && (msg.Type == "accept" || msg.Type == "counter") {
		effect.Agents = dealAgent(c, ownerOf(msg.From, h.hostName(c)))
	}
	if status == http.StatusOK {
		effect.Act = agentAct(c, msg, effect.DealID, ownerOf(msg.From, h.hostName(c)), raw)
	}
	saved, err := h.Entry.DB.CommitORP(c.Request.Context(), database.ORPRecord{
		Party: msg.From, ID: msg.ID, Hash: hash, Status: status, Reply: raw,
	}, effect)
	if err == nil {
		h.notifyWaiting(c, effect)
	}
	return saved, err
}

func (h *ORPHost) errorDoc(dns string, msg orp.Message, problem orp.Problem) map[string]any {
	doc := orp.ErrorDocument(dns, msg.From, msg.ID, problem, h.now())
	if msg.ORP == orp.Version04 {
		doc["orp"] = orp.Version04
	}
	return doc
}

func (h *ORPHost) dealMessage(dns, viewer, re string, deal database.ORPDeal, now time.Time) (map[string]any, error) {
	doc, err := h.dealSnapshot(dns, viewer, re, deal, now)
	if err != nil {
		return nil, err
	}
	warning, err := dealWarning(deal, viewer)
	if err != nil {
		return nil, err
	}
	if warning != "" {
		doc["ext"] = map[string]any{warningExt: warning}
	}
	return doc, nil
}

func (h *ORPHost) dealSnapshot(dns, viewer, re string, deal database.ORPDeal, now time.Time) (map[string]any, error) {
	if len(deal.Parties) > 0 {
		return h.manySnapshot(dns, viewer, re, deal, now)
	}
	body, err := dealBody(deal, h.publicOrigin(dns), now)
	if err != nil {
		return nil, err
	}
	return orp.DealMessage(dns, viewer, re, deal.ID, orp.DealView(body, viewer), now), nil
}

// dealWarning is what a party should know about its own part before the deal
// starts (DS15).
func dealWarning(deal database.ORPDeal, party string) (string, error) {
	if deal.State != "proposed" && deal.State != "awaiting" && deal.State != "pending" {
		return "", nil
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return "", err
	}
	return orp.ConfirmWarning(terms, func(by string) bool { return performs(deal, by, party) }), nil
}

func performs(deal database.ORPDeal, by, party string) bool {
	switch by {
	case "offerer":
		return deal.OffererParty == party
	case "acceptor":
		return deal.AcceptorParty == party
	}
	return obligorBy(deal, by) == party
}

func (h *ORPHost) dealInbox(dns, re string, deal database.ORPDeal, now time.Time) []database.ORPInboxItem {
	if len(deal.Parties) > 0 {
		return h.manyInbox(dns, re, deal, "", "", now)
	}
	return []database.ORPInboxItem{
		h.inboxDeal(dns, deal.OffererParty, deal.OffererOwner, re, deal, now),
		h.inboxDeal(dns, deal.AcceptorParty, deal.AcceptorOwner, re, deal, now),
	}
}

// causedBy names, in what each party reads, the party that moved the deal and
// the note it left.
func causedBy(inbox []database.ORPInboxItem, party string, note any) []database.ORPInboxItem {
	extensions := map[string]any{byExtension: party}
	if str(note) != "" {
		extensions[noteExtension] = note
	}
	for i, item := range inbox {
		if doc, err := decodeObject(item.Message); err == nil && doc != nil {
			doc["ext"] = extensions
			inbox[i].Message = rawJSON(doc)
		}
	}
	return inbox
}

func (h *ORPHost) inboxDeal(dns, party, owner, re string, deal database.ORPDeal, now time.Time) database.ORPInboxItem {
	if owner == "" {
		return database.ORPInboxItem{}
	}
	doc, err := h.dealMessage(dns, party, re, deal, now)
	if err != nil {
		return database.ORPInboxItem{}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return database.ORPInboxItem{}
	}
	return database.ORPInboxItem{OwnerID: owner, Message: raw}
}

// markClaimed moves a pending obligation to claimed. It does not verify it.
func markClaimed(raw json.RawMessage, obligationID string) (json.RawMessage, error) {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	found := false
	out := make([]any, 0, len(rows))
	for _, row := range rows {
		if row["id"] == obligationID {
			if row["state"] == "pending" || row["state"] == "" {
				row["state"] = "claimed"
				delete(row, "unsettled")
			}
			found = true
		}
		out = append(out, row)
	}
	if !found {
		return nil, errors.New("obligation row missing")
	}
	return json.Marshal(out)
}

func newTestDeal(offerID, offererOwner, acceptorOwner, offererParty, acceptorParty string, terms map[string]any, termsHash string, waiting map[string]any, bound []any, now time.Time) database.ORPDeal {
	termsRaw, _ := json.Marshal(terms)
	waitingRaw, _ := json.Marshal(waiting)
	boundRaw, _ := json.Marshal(bound)
	obligations, _ := json.Marshal(orp.PendingObligations(terms))
	return database.ORPDeal{
		ID:            orp.LocalID("deal_"),
		OfferID:       offerID,
		OffererOwner:  offererOwner,
		AcceptorOwner: acceptorOwner,
		OffererParty:  offererParty,
		AcceptorParty: acceptorParty,
		Terms:         termsRaw,
		TermsHash:     termsHash,
		State:         "awaiting",
		Waiting:       waitingRaw,
		Obligations:   database.JSONList(obligations),
		Bound:         database.JSONList(boundRaw),
		UpdatedAt:     now.UTC(),
		CreatedAt:     now.UTC(),
	}
}

func dealBody(deal database.ORPDeal, origin string, now time.Time) (map[string]any, error) {
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"state":      deal.State,
		"offerer":    deal.OffererParty,
		"acceptor":   deal.AcceptorParty,
		"terms":      terms,
		"terms_hash": deal.TermsHash,
		"updated":    orp.Stamp(deal.UpdatedAt),
	}
	if deal.UpdatedAt.IsZero() {
		body["updated"] = orp.Stamp(now)
	}
	if deal.OfferID != "" {
		body["offer"] = deal.OfferID
	}
	if len(deal.Bound) > 0 && string(deal.Bound) != "null" && string(deal.Bound) != "[]" {
		var bound any
		if err = json.Unmarshal(deal.Bound, &bound); err != nil {
			return nil, err
		}
		body["bound"] = bound
	}
	if len(deal.Obligations) > 0 {
		var obligations any
		if err = json.Unmarshal(deal.Obligations, &obligations); err != nil {
			return nil, err
		}
		stripPrivateObligationFields(obligations)
		body["obligations"] = obligations
	}
	if len(deal.Waiting) > 0 && string(deal.Waiting) != "null" {
		waiting, err := decodeObject(deal.Waiting)
		if err != nil {
			return nil, err
		}
		body["waiting"] = waiting
	}
	// The 0.3 tracked-link doc mirrors the 0.4 wire shape so a party reads
	// tracking the same way on either deal kind.
	if len(deal.Tracking) > 0 && string(deal.Tracking) != "null" {
		var doc orp.Many
		if err := json.Unmarshal(deal.Tracking, &doc); err != nil {
			return nil, err
		}
		if len(doc.Tracking) > 0 {
			rows := make([]any, len(doc.Tracking))
			for i, entry := range doc.Tracking {
				clicks, share := orp.ClickReadout(doc, entry.Obligation)
				item := map[string]any{
					"obligation":  entry.Obligation,
					"link":        strings.TrimRight(origin, "/") + "/go/" + entry.Token,
					"destination": entry.Destination,
					"status":      entry.Status,
					"param":       entry.Param,
					"clicks":      clicks,
					"click_share": share,
				}
				if entry.Alias != "" {
					item["alias"] = entry.Alias
				}
				for _, receipt := range doc.LinkReceipts {
					if receipt.Obligation != entry.Obligation || receipt.ID == "" || receipt.VerifiedAt == "" {
						continue
					}
					method := receipt.Method
					if method == "" {
						method = "link"
					}
					item["receipt"] = map[string]any{
						"id": receipt.ID, "method": method, "verified_at": receipt.VerifiedAt,
					}
					break
				}
				rows[i] = item
			}
			body["tracking"] = rows
		}
	}
	return body, nil
}

// approvedByWire is the 0.4 list a counterparty can fetch.
// party is the seat id already on the deal. Two accepts stay two entries.
// It has no name, email, or owner id.
func approvedByWire(rows []database.DealApproval, extra []orp.Approval) []any {
	type pair struct{ step, party, by string }
	var ordered []pair
	seen := map[string]bool{}
	add := func(step, party, by string) {
		if step == "" || party == "" || (by != "agent" && by != "owner") {
			return
		}
		key := step + "\x00" + party + "\x00" + by
		if seen[key] {
			return
		}
		seen[key] = true
		ordered = append(ordered, pair{step, party, by})
	}
	for _, row := range rows {
		add(row.Step, row.Party, row.By)
	}
	for _, row := range extra {
		add(row.Step, row.Party, row.By)
	}
	if len(ordered) == 0 {
		return nil
	}
	out := make([]any, len(ordered))
	for i, row := range ordered {
		out[i] = map[string]any{"step": row.step, "party": row.party, "approved_by": row.by}
	}
	return out
}

func waitingOn(party, step string, reasons []any, origin string, now time.Time) map[string]any {
	esc := orp.LocalID("esc_")
	return map[string]any{
		"party":      party,
		"step":       step,
		"since":      orp.Stamp(now),
		"escalation": esc,
		"reasons":    reasons,
		"url":        orp.ApproveURL(origin, esc),
	}
}

func waitingOnListing(party, ownerID, id string, reasons []any, origin string, now time.Time) map[string]any {
	waiting := waitingOn(party, "list", reasons, origin, now)
	escalation, _ := waiting["escalation"].(string)
	waiting["url"] = orp.ListingApproveURL(origin, escalation, ownerID, id)
	return waiting
}

func mandate(party string, at time.Time) map[string]any {
	return map[string]any{
		"party":     party,
		"authority": map[string]any{"type": "mandate"},
		"at":        orp.Stamp(at),
	}
}

// bindMandates records a mandate for each party that is not already bound.
// The deal schema allows two bound rows.
func bindMandates(raw json.RawMessage, offerer, acceptor string, now time.Time) (json.RawMessage, error) {
	rows := []map[string]any{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
	}
	have := map[string]bool{}
	for _, row := range rows {
		if party, _ := row["party"].(string); party != "" {
			have[party] = true
		}
	}
	for _, party := range []string{offerer, acceptor} {
		if party == "" || have[party] {
			continue
		}
		rows = append(rows, mandate(party, now))
		have[party] = true
	}
	if len(rows) > 2 {
		return nil, errors.New("too many bound parties")
	}
	return json.Marshal(rows)
}

func stepOff(step, message string) orp.Problem {
	return orp.Problem{Status: http.StatusForbidden, Code: "step_off", Message: message, Step: step}
}

func wholeLimit(value any) (int, bool) {
	switch n := value.(type) {
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}

func decodeObject(raw json.RawMessage) (map[string]any, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func writeORPBytes(c *gin.Context, status int, body []byte) {
	c.Header("Cache-Control", "no-store")
	c.Data(status, "application/json; charset=utf-8", body)
}

func writeHTML(c *gin.Context, status int, body string) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex")
	c.Data(status, "text/html; charset=utf-8", []byte(body))
}

// setApproveFrameHeaders keeps the approval and claim documents out of a
// frame. Their handlers set it before any return. The referrer policy has to
// let a form send its Origin, which no-referrer turns into null.
func setApproveFrameHeaders(c *gin.Context) {
	c.Header("X-Frame-Options", "DENY")
	c.Header("Content-Security-Policy", "frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	c.Header("Referrer-Policy", "strict-origin")
}
