package handlers

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

func addOwnerApprovalURL(doc map[string]any, origin string) string {
	body, _ := doc["body"].(map[string]any)
	waiting, _ := body["waiting"].(map[string]any)
	esc, _ := waiting["escalation"].(string)
	if esc == "" {
		return ""
	}
	link := orp.OwnerApproveURL(origin, esc)
	ext, _ := doc["ext"].(map[string]any)
	if ext == nil {
		ext = map[string]any{}
		doc["ext"] = ext
	}
	ext["dev.allagio.owner-approval"] = map[string]any{"owner_approval_url": link}
	return link
}

func approvalURLInMessage(raw json.RawMessage, origin string) json.RawMessage {
	doc, err := decodeObject(raw)
	if err == nil && addOwnerApprovalURL(doc, origin) != "" {
		if encoded, err := json.Marshal(doc); err == nil {
			return encoded
		}
	}
	return raw
}

func listingWaiting(body map[string]any, version string) json.RawMessage {
	waiting, ok := body["waiting"].(map[string]any)
	if !ok {
		return nil
	}
	stored := make(map[string]any, len(waiting)+1)
	for key, value := range waiting {
		stored[key] = value
	}
	stored["version"] = version
	if expires, ok := body["expires"].(string); ok {
		stored["expires"] = expires
	}
	raw, _ := json.Marshal(stored)
	return raw
}

func approvalError(c *gin.Context, status int, reason string) {
	c.JSON(status, gin.H{"reason": reason})
}

func listingExpired(row database.ORPListingApproval, waiting map[string]any, now time.Time) bool {
	if expires, _ := waiting["expires"].(string); expires != "" {
		if deadline, err := time.Parse(time.RFC3339, expires); err == nil && !now.Before(deadline) {
			return true
		}
	}
	terms, _ := decodeObject(row.Terms)
	return row.Kind == "offer" && orp.OfferExpired(terms, now)
}

func (h *ORPHost) approveListingAgent(c *gin.Context, dns, ownerID string) {
	row, found, err := h.Entry.DB.GetORPListingApproval(c.Request.Context(), c.Param("id"))
	switch {
	case err != nil:
		h.writeProblem(c, dns, "", "", internalProblem(), false)
	case !found:
		h.writeProblem(c, dns, "", "", orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such escalation."}, false)
	case row.OwnerID != ownerID:
		h.writeProblem(c, dns, "", "", orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the waiting party may approve."}, false)
	default:
		waiting, err := decodeObject(row.Waiting)
		if err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
		if listingExpired(row, waiting, h.now()) {
			h.writeProblem(c, dns, "", "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The listing has expired."}, false)
			return
		}
		steps, err := h.Entry.DB.HumanApprovalSteps(c.Request.Context(), ownerID)
		if err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
		if humanStepOn(steps, waiting) {
			writeOwnerApproval(c)
			return
		}
		h.finishListingDecision(c, dns, row, waiting, "agent", true)
	}
}

func (h *ORPHost) legacyListingPage(c *gin.Context) bool {
	row, found, err := h.Entry.DB.GetORPListingApproval(c.Request.Context(), c.Param("id"))
	if err != nil || !found {
		return false
	}
	if purposePreview(c) {
		writePreview(c)
		return true
	}
	owner, signedIn := h.signedInOwner(c)
	if !signedIn || c.GetHeader("Authorization") != "" {
		h.writeOwnerApprovalFor(c, row.OwnerID)
		return true
	}
	if owner.ID != row.OwnerID {
		approvalError(c, http.StatusForbidden, "forbidden")
		return true
	}
	terms, _ := decodeObject(row.Terms)
	writeHTML(c, http.StatusOK, orp.OwnerApprovePage(orp.TermsTitle(terms), orp.DisclosureLabel(terms), orp.ApproveURL("", c.Param("id")), owner.CSRF))
	return true
}

func (h *ORPHost) approveListingOwner(c *gin.Context) {
	origin, dns := h.origin(c)
	row, found, err := h.Entry.DB.GetORPListingApproval(c.Request.Context(), c.Param("id"))
	switch {
	case err != nil:
		approvalError(c, http.StatusInternalServerError, "unavailable")
	case !found:
		approvalError(c, http.StatusNotFound, "not_found")
	default:
		owner, ok := h.signedInOwner(c)
		if !ok {
			writeOwnerApproval(c)
			return
		}
		if owner.ID != row.OwnerID || !ownerFormCSRF(c, origin, owner.CSRF) {
			approvalError(c, http.StatusForbidden, "forbidden")
			return
		}
		waiting, _ := decodeObject(row.Waiting)
		h.finishListingDecision(c, dns, row, waiting, "owner", true)
	}
}

func (h *ORPHost) finishListingDecision(c *gin.Context, dns string, row database.ORPListingApproval, waiting map[string]any, by string, approve bool) {
	now := h.now()
	if listingExpired(row, waiting, now) {
		approvalError(c, http.StatusConflict, "expired")
		return
	}
	state := "denied"
	if approve {
		state = "listed"
	}
	body := map[string]any{"id": row.ID, "state": state, "listed": approve}
	if approve {
		body["approved_by"] = by
	}
	version, _ := waiting["version"].(string)
	doc := orp.ListedOffer(dns, row.Party, "", body, now)
	if row.Kind == "space" {
		body["action"], body["status"] = "listed", state
		body["space"] = row.Terms
		doc = orp.SpaceReply(dns, row.Party, "", body, now)
	} else {
		body["terms"], body["terms_hash"] = row.Terms, row.TermsHash
		if version == orp.Version04 {
			doc["orp"] = version
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	id := c.Param("id")
	effect := database.ORPEffect{
		ListingDecision: &database.ORPListingDecision{Listing: row, Escalation: id, Approve: approve},
		Inbox:           []database.ORPInboxItem{{OwnerID: row.OwnerID, Message: raw}},
	}
	h.finishRaw(c, orp.Message{ORP: version, ID: orp.NewMessageID(), From: row.Party}, orp.ContentHash(map[string]any{"escalation": id, "decision": state}), http.StatusOK, raw, effect)
}

func acceptsApprovalJSON(header string) bool {
	for _, item := range strings.Split(header, ",") {
		media, parameters, err := mime.ParseMediaType(strings.TrimSpace(item))
		if err == nil && media == "application/json" && parameters["q"] != "0" {
			return true
		}
	}
	return false
}

func (h *ORPHost) ownerApprovalJSON(c *gin.Context) {
	setApproveFrameHeaders(c)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex")
	c.Header("Vary", "Accept")
	get := c.Request.Method == http.MethodGet
	if get && !acceptsApprovalJSON(c.GetHeader("Accept")) {
		writeHTML(c, http.StatusOK, ownerApprovalPage())
		return
	}
	owner, signedIn := h.signedInOwner(c)
	if !signedIn || c.GetHeader("Authorization") != "" {
		c.JSON(http.StatusUnauthorized, gin.H{"reason": "sign_in", "sign_in": "/auth/login"})
		return
	}
	if purposePreview(c) {
		writePreview(c)
		return
	}
	origin, dns := h.origin(c)
	id := c.Param("id")
	deal, dealFound, err := h.Entry.DB.GetORPDealByEscalation(c.Request.Context(), id)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	var listing database.ORPListingApproval
	if !dealFound {
		var found bool
		listing, found, err = h.Entry.DB.GetORPListingApproval(c.Request.Context(), id)
		if err != nil {
			approvalError(c, http.StatusInternalServerError, "unavailable")
			return
		}
		if !found {
			approvalError(c, http.StatusNotFound, "not_found_or_resolved")
			return
		}
	}
	waitRaw, termsRaw := deal.Waiting, deal.Terms
	if !dealFound {
		waitRaw, termsRaw = listing.Waiting, listing.Terms
	}
	waiting, err := decodeObject(waitRaw)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	party, _ := waiting["party"].(string)
	waitingOwner := h.ownerOf(deal, party)
	if !dealFound {
		waitingOwner = listing.OwnerID
	}
	if waitingOwner != owner.ID {
		approvalError(c, http.StatusForbidden, "forbidden")
		return
	}
	if dealFound && deal.State != "awaiting" {
		approvalError(c, http.StatusConflict, "state_conflict")
		return
	}
	if !dealFound && listingExpired(listing, waiting, h.now()) {
		approvalError(c, http.StatusConflict, "expired")
		return
	}
	if !get {
		contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if contentType != "application/json" {
			approvalError(c, http.StatusUnsupportedMediaType, "json_required")
			return
		}
		if !ownerFormCSRF(c, origin, owner.CSRF) {
			approvalError(c, http.StatusForbidden, "csrf_required")
			return
		}
		approve := strings.HasSuffix(c.FullPath(), "/approve")
		if !dealFound {
			h.finishListingDecision(c, dns, listing, waiting, "owner", approve)
		} else if approve {
			h.performOwnerDealApproval(c, dns, deal, party, waiting)
		} else {
			h.denyOwnerDeal(c, dns, deal, party, waiting)
		}
		return
	}
	step, _ := waiting["step"].(string)
	labels := map[string]string{"accept": "Accept deal", "list": "List offer", "share": "Share obligation", "revoke": "Revoke deal", "settle": "Settle payment"}
	label := labels[step]
	if listing.Kind == "space" {
		label = "List space"
	} else if step == "revoke" && waiting["scope"] == "obligation" {
		label = "Revoke obligation"
	}
	if label == "" {
		label = "Approve pending action"
	}
	parties, err := h.approvalParties(c, deal, listing, party)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	path := orp.OwnerApproveURL("", id)
	data := gin.H{
		"escalation": gin.H{"id": id, "state": "waiting", "step": step, "created_at": waiting["since"], "reasons": waiting["reasons"]},
		"action":     gin.H{"kind": step, "label": label, "scope": waiting["scope"], "obligation": waiting["obligation"]},
		"deal":       nil, "parties": parties, "terms": termsRaw,
		"csrf": owner.CSRF, "approve_url": path + "/approve", "deny_url": path + "/deny",
	}
	if dealFound {
		data["deal"] = gin.H{"id": deal.ID, "state": deal.State, "terms_hash": deal.TermsHash}
	} else {
		data["listing"] = gin.H{"id": listing.ID, "kind": listing.Kind, "state": "waiting"}
	}
	c.JSON(http.StatusOK, data)
}

func (h *ORPHost) approvalParties(c *gin.Context, deal database.ORPDeal, listing database.ORPListingApproval, waitingParty string) ([]gin.H, error) {
	seats := []orp.Seat{}
	switch {
	case listing.Kind == "space":
		seats = append(seats, orp.Seat{ID: listing.Party, Owner: listing.OwnerID, Role: "publisher"})
	case listing.ID != "":
		seats = append(seats, orp.Seat{ID: listing.Party, Owner: listing.OwnerID, Role: "offerer"})
	case len(deal.Parties) > 0 && string(deal.Parties) != "null":
		doc, err := orp.DecodeMany(deal.Parties)
		if err != nil {
			return nil, err
		}
		seats = doc.Seats
	default:
		seats = append(seats,
			orp.Seat{ID: deal.OffererParty, Owner: deal.OffererOwner, Role: "offerer"},
			orp.Seat{ID: deal.AcceptorParty, Owner: deal.AcceptorOwner, Role: "acceptor"})
	}
	parties := make([]gin.H, 0, len(seats))
	for _, seat := range seats {
		if seat.ID == "" {
			continue
		}
		name := ""
		if seat.Owner != "" {
			var err error
			name, err = h.Entry.DB.OwnerApprovalName(c.Request.Context(), seat.Owner)
			if err != nil {
				return nil, err
			}
		}
		if name == "" {
			name = seat.Role
		}
		parties = append(parties, gin.H{"id": seat.ID, "role": seat.Role, "name": name, "waiting": seat.ID == waitingParty, "terms": seat.Terms})
	}
	return parties, nil
}

func (h *ORPHost) denyOwnerDeal(c *gin.Context, dns string, deal database.ORPDeal, party string, waiting map[string]any) {
	state := "declined"
	switch waiting["step"] {
	case "revoke", "share", "settle":
		if prior, _ := waiting["prior_state"].(string); prior == "proposed" || prior == "pending" || prior == "declined" {
			state = prior
		} else {
			state = "active"
		}
	}
	now := h.now()
	effect := h.moveDeal(&deal, state, []string{"awaiting"}, now)
	effect.ExpectEscalation, effect.ClearWaiting = c.Param("id"), true
	deal.Waiting = nil
	effect.Inbox = h.dealInbox(dns, "", deal, now)
	doc, err := h.dealMessage(dns, party, "", deal, now)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
		return
	}
	_, err = h.Entry.DB.CommitORP(c.Request.Context(), database.ORPRecord{
		Party: party, ID: orp.NewMessageID(), Hash: orp.ContentHash(map[string]any{"deny": effect.ExpectEscalation}), Status: http.StatusOK, Reply: raw,
	}, effect)
	if errors.Is(err, database.ErrORPState) {
		approvalError(c, http.StatusConflict, "state_conflict")
	} else if err != nil {
		approvalError(c, http.StatusInternalServerError, "unavailable")
	} else {
		writeORPBytes(c, http.StatusOK, raw)
	}
}
