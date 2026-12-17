package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const counterBaseExtension = "dev.allagio.counter-base"

type offerBoardItem struct {
	OfferID          string         `json:"offer_id"`
	OwnerPublicRef   string         `json:"owner_public_ref"`
	TermsSummary     map[string]any `json:"terms_summary"`
	NegotiableFields []string       `json:"negotiable_fields"`
}

func mountORPOfferBoard(h *ORPHost, r gin.IRouter) {
	r.GET("/orp/offer-board", h.offerBoard)
	r.PUT("/orp/offers/:id/negotiable-fields", h.declareNegotiableFields)
	r.POST("/orp/offers/:id/proposals", h.proposeDifferentTerms)
	r.POST("/orp/deals/:id/counter", h.counterOffer)
}

func boardTerms(raw []byte, now time.Time) (map[string]any, bool) {
	terms, err := decodeObject(raw)
	if err != nil {
		return nil, false
	}
	if _, bad := orp.CheckTerms(terms, "/terms"); bad {
		return nil, false
	}
	if end, _ := terms["ends"].(string); end != "" {
		if at, err := time.Parse(time.RFC3339, end); err == nil && !at.After(now) {
			return nil, false
		}
	}
	return terms, true
}

type boardField struct {
	object map[string]any
	key    string
}

func boardFields(terms map[string]any) map[string]boardField {
	out := map[string]boardField{"categories": {terms, "categories"}}
	for index, item := range terms["obligations"].([]any) {
		obligation := item.(map[string]any)
		prefix := "obligations." + strconv.Itoa(index) + "."
		switch obligation["action"] {
		case "pay":
			for _, key := range []string{"amount", "cap", "window"} {
				out[prefix+key] = boardField{obligation, key}
			}
		case "place":
			out[prefix+"space"] = boardField{obligation, "space"}
			out[prefix+"keep"] = boardField{obligation, "keep"}
		case "comment", "repost":
			out[prefix+"keep"] = boardField{obligation, "keep"}
		}
	}
	return out
}

func (h *ORPHost) offerBoard(c *gin.Context) {
	_, dns := h.origin(c)
	now := h.now()
	const boardLimit = 50
	items := make([]offerBoardItem, 0, boardLimit)
	var after *database.ORPBoardOffer
	for len(items) < boardLimit {
		rows, err := h.Entry.DB.ListORPBoardOffers(c.Request.Context(), now, after)
		if err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
		for _, row := range rows {
			if terms, ok := boardTerms(row.Terms, now); ok {
				items = append(items, projectBoardOffer(row, terms))
				if len(items) == boardLimit {
					break
				}
			}
		}
		if len(rows) < database.ORPBoardOfferPageSize {
			break
		}
		after = &rows[len(rows)-1]
	}
	writeORP(c, http.StatusOK, gin.H{"items": items}, false)
}

func projectBoardOffer(row database.ORPBoardOffer, terms map[string]any) offerBoardItem {
	fields := boardFields(terms)
	declared := []string{}
	values := map[string]any{}
	for _, path := range row.NegotiableFields {
		field, ok := fields[path]
		if !ok {
			continue
		}
		declared = append(declared, path)
		value := field.object[field.key]
		if field.key == "space" {
			space, _ := value.(map[string]any)
			value = space["kinds"]
		}
		if value != nil {
			values[path] = value
		}
	}
	actions := []any{}
	for _, raw := range terms["obligations"].([]any) {
		actions = append(actions, raw.(map[string]any)["action"])
	}
	summary := map[string]any{"title": terms["title"], "actions": actions, "values": values}
	if kind := terms["kind"]; kind != nil {
		summary["kind"] = kind
	}
	return offerBoardItem{row.ID, row.Party, summary, declared}
}

func (h *ORPHost) boardActionObject(c *gin.Context, dns, party string) (map[string]any, bool) {
	raw, problem, ok := readORPBody(c)
	if !ok {
		h.writeProblem(c, dns, party, "", problem, false)
		return nil, false
	}
	value, problem, ok := orp.DecodeJSON(raw)
	if !ok {
		h.writeProblem(c, dns, party, "", problem, false)
		return nil, false
	}
	obj, ok := value.(map[string]any)
	if !ok || orp.DirtyPointer(value) != "" {
		h.writeProblem(c, dns, party, "", orp.Invalid("Expected a JSON object with valid fields.", ""), false)
		return nil, false
	}
	return obj, true
}

func (h *ORPHost) allowBoardAction(c *gin.Context, dns, party, ownerID string, signedType string) bool {
	if signedType != "" {
		keys, err := h.Entry.DB.PartyKeys(c.Request.Context(), ownerID)
		if err != nil {
			h.writeProblem(c, dns, party, "", internalProblem(), false)
			return false
		}
		if len(keys) > 0 {
			h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "A party with a registered key must send a signed ORP envelope."}, false)
			return false
		}
	}
	if h.MessageLimiter != nil && !h.MessageLimiter.Allow(ownerID) {
		h.writeProblem(c, dns, party, "", rateLimited("Too many messages from this party."), false)
		return false
	}
	return true
}

func (h *ORPHost) declareNegotiableFields(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	if !h.allowBoardAction(c, dns, party, grant.OwnerID, "") {
		return
	}
	obj, ok := h.boardActionObject(c, dns, party)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	offer, found, err := h.Entry.DB.GetORPOfferOwned(ctx, c.Param("id"), grant.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !found {
		h.boardOfferNotFound(c, dns, party)
		return
	}
	terms, valid := boardTerms(offer.Terms, h.now())
	raw, shape := obj["negotiable_fields"].([]any)
	if !valid || !shape || len(obj) != 1 {
		h.writeProblem(c, dns, party, "", orp.Invalid("Expected negotiable_fields for a standing ORP 0.3 offer.", "/negotiable_fields"), false)
		return
	}
	allowed := boardFields(terms)
	fields := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, value := range raw {
		field, _ := value.(string)
		if _, ok := allowed[field]; !ok || seen[field] {
			h.writeProblem(c, dns, party, "", orp.Invalid("Each negotiable field must name a distinct supported term.", "/negotiable_fields"), false)
			return
		}
		seen[field] = true
		fields = append(fields, field)
	}
	sort.Strings(fields)
	changed, err := h.Entry.DB.SetORPNegotiableFields(ctx, offer, fields)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !changed {
		h.boardOfferNotFound(c, dns, party)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"negotiable_fields": fields}, false)
}

func (h *ORPHost) boardOfferNotFound(c *gin.Context, dns, party string) {
	h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such offer for this sender."}, false)
}

func (h *ORPHost) proposeDifferentTerms(c *gin.Context) {
	origin, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	if !h.allowBoardAction(c, dns, party, grant.OwnerID, "offer") {
		return
	}
	obj, ok := h.boardActionObject(c, dns, party)
	if !ok {
		return
	}
	changes, ok := obj["changes"].(map[string]any)
	if !ok || len(changes) == 0 || len(obj) != 1 {
		h.writeProblem(c, dns, party, "", orp.Invalid("Provide changes to one or more declared negotiable fields.", "/changes"), false)
		return
	}
	now := h.now()
	offer, found, err := h.Entry.DB.GetORPBoardOffer(c.Request.Context(), now, c.Param("id"))
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	if !found {
		h.boardOfferNotFound(c, dns, party)
		return
	}
	terms, ok := boardTerms(offer.Terms, now)
	if !ok {
		h.boardOfferNotFound(c, dns, party)
		return
	}
	if offer.OwnerID == grant.OwnerID {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "A party cannot negotiate its own offer."}, false)
		return
	}
	declared := map[string]bool{}
	for _, field := range offer.NegotiableFields {
		declared[field] = true
	}
	fields := boardFields(terms)
	for path, value := range changes {
		field, ok := fields[path]
		if !ok || !declared[path] {
			h.writeProblem(c, dns, party, "", orp.Invalid("A change names a field the owner did not mark negotiable.", "/changes"), false)
			return
		}
		field.object[field.key] = value
	}
	if problem, bad := orp.CheckTerms(terms, "/terms"); bad {
		h.writeProblem(c, dns, party, "", problem, false)
		return
	}
	revised := orp.TermsHash(terms)
	if revised == offer.TermsHash {
		h.writeProblem(c, dns, party, "", orp.Invalid("The proposal must change the listed terms.", "/changes"), false)
		return
	}
	ownerMode, err := h.placementMode(c, offer.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	proposerMode, err := h.placementMode(c, grant.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	proposerPlaces := orp.Places(terms, "acceptor")
	if (orp.Places(terms, "offerer") && ownerMode == database.ModeOff) ||
		(proposerPlaces && proposerMode == database.ModeOff) {
		h.writeProblem(c, dns, party, "", stepOff("negotiate", "A party is not taking this placement."), false)
		return
	}
	if proposerPlaces && proposerMode == database.ModeAsk {
		steps, err := h.Entry.DB.HumanApprovalSteps(c.Request.Context(), grant.OwnerID)
		if err != nil {
			h.writeProblem(c, dns, party, "", internalProblem(), false)
			return
		}
		if humanStepOn(steps, map[string]any{"step": "accept", "reasons": holdReasons(proposerMode, proposerPlaces)}) {
			h.writeProblem(c, dns, party, "", orp.Problem{
				Status: http.StatusConflict, Code: "proposer_approval_required",
				Message: "This placement requires the proposer's human approval. Use the standard approval flow instead.",
			}, false)
			return
		}
	}
	msg := orp.Message{ORP: orp.Version, ID: orp.NewMessageID(), From: party}
	hash := orp.ContentHash(obj)
	if h.refuseRoom(c, dns, msg, hash, offer.OwnerID, grant.OwnerID) {
		return
	}
	waiting := waitingOn(offer.Party, "accept", holdReasons(ownerMode, orp.Places(terms, "offerer")), origin, now)
	deal := newTestDeal(offer.ID, offer.OwnerID, grant.OwnerID, offer.Party, party, terms, revised, waiting, nil, now)
	deal.State = "proposed"
	h.commitDeal(c, dns, msg, hash, deal, now, &offer)
}

func (h *ORPHost) counterOffer(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	if !h.allowBoardAction(c, dns, party, grant.OwnerID, "counter") {
		return
	}
	obj, ok := h.boardActionObject(c, dns, party)
	if !ok {
		return
	}
	base, _ := obj["base_terms_hash"].(string)
	terms, valid := obj["terms"].(map[string]any)
	if len(obj) != 2 || base == "" || !valid {
		h.writeProblem(c, dns, party, "", orp.Invalid("base_terms_hash and terms are required.", ""), false)
		return
	}
	id, now := orp.NewMessageID(), h.now()
	envelope := map[string]any{
		"orp": orp.Version, "type": "counter", "id": id, "ts": orp.Stamp(now),
		"from": party, "deal": c.Param("id"), "body": map[string]any{"terms": terms},
		"ext": map[string]any{counterBaseExtension: base},
	}
	msg, problem, ok := orp.ParseEnvelope(envelope)
	if !ok {
		h.writeProblem(c, dns, party, id, problem, false)
		return
	}
	h.counter(c, dns, msg, orp.ContentHash(envelope), grant.OwnerID, base)
}
