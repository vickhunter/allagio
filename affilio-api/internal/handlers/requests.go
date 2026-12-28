package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

const (
	requestExtension = "dev.allagio.request"
	noteExtension    = "dev.allagio.note"
	byExtension      = "dev.allagio.by"
	requestResults   = 20
	requestPrefix    = "req_"
)

var (
	requestAddress  = regexp.MustCompile(`(?i)\b(?:https?://|www\.)`)
	requestCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
)

// requestBody is what an owner looks for, in the words others will read.
type requestBody struct {
	Title      string        `json:"title"`
	LookingFor string        `json:"looking_for"`
	Gives      string        `json:"gives"`
	SpaceKinds []string      `json:"space_kinds,omitempty"`
	Topics     []string      `json:"topics,omitempty"`
	Price      *requestPrice `json:"price,omitempty"`
}

type requestPrice struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

func (b requestBody) problem() (orp.Problem, bool) {
	for _, field := range []struct {
		name, text string
		max        int
	}{{"title", b.Title, 120}, {"looking_for", b.LookingFor, 1000}, {"gives", b.Gives, 280}} {
		if strings.TrimSpace(field.text) == "" || utf8.RuneCountInString(field.text) > field.max {
			return orp.Invalid(field.name+" is required, with at most "+strconv.Itoa(field.max)+" characters.", "/"+field.name), true
		}
		if showsContact(field.text) {
			return orp.Invalid("A request shows no contact details or web addresses. Put them in the deal.", "/"+field.name), true
		}
	}
	if len(b.SpaceKinds) > 5 || slices.ContainsFunc(b.SpaceKinds, func(kind string) bool { return !orp.ValidSpaceKind(kind) }) {
		return orp.Invalid("space_kinds takes up to 5 kinds of space, such as web.article or newsletter.issue.", "/space_kinds"), true
	}
	if len(b.Topics) > 0 && !orp.ValidCategories(b.Topics) {
		return orp.Invalid("topics takes up to 5 lowercase subjects, such as software.ai.", "/topics"), true
	}
	if b.Price != nil && (b.Price.AmountMinor < 1 || !requestCurrency.MatchString(b.Price.Currency)) {
		return orp.Invalid("price takes amount_minor above zero and a three-letter currency.", "/price"), true
	}
	return orp.Problem{}, false
}

// showsContact reports text that names a web address or how to reach a person.
func showsContact(text string) bool {
	return requestAddress.MatchString(text) || services.StripDraftPII(text) != strings.Join(strings.Fields(text), " ")
}

func mountRequests(h *ORPHost, r gin.IRouter) {
	r.GET("/v1/requests", h.findRequests)
	r.POST("/v1/requests", h.createRequest)
	r.GET("/v1/requests/mine", h.myRequests)
	r.GET("/v1/requests/:id", h.readRequest)
	r.POST("/v1/requests/:id/renew", h.renewRequest)
	r.POST("/v1/requests/:id/close", h.closeRequest)
	r.POST("/v1/requests/:id/answers", h.answerRequest)
}

// requestCard is what anyone may see of a request.
func requestCard(r database.Request) map[string]any {
	card := map[string]any{"id": r.ID, "asks": r.Body}
	if r.ExpiresAt != nil {
		card["expires_at"] = orp.Stamp(*r.ExpiresAt)
	}
	return card
}

// findRequests searches the listed requests. A bearer leaves out the requests
// of its own account, which it could not answer.
func (h *ORPHost) findRequests(c *gin.Context) {
	_, dns := h.origin(c)
	if h.SuggestLimiter != nil && !h.SuggestLimiter.Allow(h.clientIP(c)) {
		h.writeProblem(c, dns, "", "", rateLimited("Too many searches from this address."), false)
		return
	}
	limit := 5
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > requestResults {
			h.writeProblem(c, dns, "", "", orp.Invalid("limit is a whole number from 1 to 20.", "/limit"), false)
			return
		}
		limit = n
	}
	ownerID := ""
	if _, ok := presentedBearer(c); ok {
		grant, ok := h.bearer(c, dns)
		if !ok {
			return
		}
		ownerID = grant.OwnerID
	}
	found, err := h.Entry.DB.ShownRequests(c.Request.Context(), ownerID, h.now(), searchPoolSize)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	listings := make([]orp.Listing, 0, len(found))
	for _, request := range found {
		var body requestBody
		if err := json.Unmarshal(request.Body, &body); err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
		card := map[string]any{"request": requestCard(request), "party": request.Party}
		words := append([]string{body.LookingFor, body.Gives}, body.Topics...)
		listings = append(listings, orp.RequestListing(card, body.Title, words, body.SpaceKinds))
	}
	items := searchDraft(c.Query("text")).rank(listings, limit)
	writeORP(c, http.StatusOK, gin.H{"requests": items}, false)
}

// readRequest shows one listed request to anyone.
func (h *ORPHost) readRequest(c *gin.Context) {
	_, dns := h.origin(c)
	request, found, err := h.Entry.DB.ShownRequest(c.Request.Context(), c.Param("id"), h.now())
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	if !found {
		h.writeNoRequest(c, dns)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"request": requestCard(request), "party": request.Party}, false)
}

// requestCaller reads the bearer and, for a call that writes, its JSON object.
func (h *ORPHost) requestCaller(c *gin.Context, dns, signedType string, into any) (ownerID string, ok bool) {
	grant, ok := h.bearer(c, dns)
	if !ok {
		return "", false
	}
	return grant.OwnerID, h.callerMayAct(c, dns, grant.OwnerID, signedType, into)
}

// callerMayAct applies the message limits and reads the body into a value. It
// answers when the call can't go on.
func (h *ORPHost) callerMayAct(c *gin.Context, dns, ownerID, signedType string, into any) bool {
	party := orp.MemberParty(dns, ownerID)
	if !h.allowBoardAction(c, dns, party, ownerID, signedType) {
		return false
	}
	if into == nil {
		return true
	}
	obj, ok := h.boardActionObject(c, dns, party)
	if !ok {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(rawJSON(obj)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		h.writeProblem(c, dns, party, "", orp.Invalid("The request has a field that is unknown or has the wrong type.", ""), false)
		return false
	}
	return true
}

// requestListing reads the owner's choice for listing. The request waits when
// the choice is ask.
func (h *ORPHost) requestListing(c *gin.Context, dns, ownerID string) (waiting, ok bool) {
	mode, err := h.listMode(c, ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return false, false
	}
	if mode == database.ModeOff {
		h.writeProblem(c, dns, "", "", stepOff("list", "The owner has turned off this step, so this agent cannot list a request."), false)
		return false, false
	}
	return mode != database.ModeAuto, true
}

func (h *ORPHost) writeRequestState(c *gin.Context, status int, ownerID, id string, waiting bool) {
	reply := gin.H{"id": id, "status": "listed"}
	if waiting {
		question, err := h.waitingForOwner(c, ownerID, id)
		if err != nil {
			_, dns := h.origin(c)
			h.writeRequestError(c, dns, err)
			return
		}
		reply["status"], reply["waiting"] = "waiting", question
	}
	writeORP(c, status, reply, false)
}

func (h *ORPHost) createRequest(c *gin.Context) {
	_, dns := h.origin(c)
	var body requestBody
	ownerID, ok := h.requestCaller(c, dns, "", &body)
	if !ok {
		return
	}
	if problem, bad := body.problem(); bad {
		h.writeProblem(c, dns, "", "", problem, false)
		return
	}
	waiting, ok := h.requestListing(c, dns, ownerID)
	if !ok {
		return
	}
	id := orp.LocalID(requestPrefix)
	err := h.Entry.DB.CreateRequest(c.Request.Context(), database.Request{
		ID: id, OwnerID: ownerID, Party: orp.MemberParty(dns, ownerID), Body: rawJSON(body),
		Waiting: waiting, CreatedAt: h.now().UTC(), AgentID: agentID(c),
	})
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	h.writeRequestState(c, http.StatusCreated, ownerID, id, waiting)
}

func (h *ORPHost) renewRequest(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "", nil)
	if !ok {
		return
	}
	waiting, ok := h.requestListing(c, dns, ownerID)
	if !ok {
		return
	}
	id := c.Param("id")
	renewed, err := h.Entry.DB.RenewRequest(c.Request.Context(), ownerID, agentID(c), id, waiting, h.now().UTC())
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	if !renewed {
		h.writeNoRequest(c, dns)
		return
	}
	h.writeRequestState(c, http.StatusOK, ownerID, id, waiting)
}

func (h *ORPHost) closeRequest(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "", nil)
	if !ok {
		return
	}
	closed, err := h.Entry.DB.CloseRequest(c.Request.Context(), ownerID, c.Param("id"), h.now().UTC())
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	if !closed {
		h.writeNoRequest(c, dns)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"id": c.Param("id"), "status": "closed"}, false)
}

func (h *ORPHost) myRequests(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "", nil)
	if !ok {
		return
	}
	mine, err := h.Entry.DB.RequestsByOwner(c.Request.Context(), ownerID)
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	items := make([]map[string]any, 0, len(mine))
	for _, request := range mine {
		card := requestCard(request)
		card["status"], card["waiting"], card["answers"] = requestStatus(request, h.now()), request.Waiting, request.Answers
		items = append(items, card)
	}
	writeORP(c, http.StatusOK, gin.H{"requests": items}, false)
}

func requestStatus(r database.Request, now time.Time) string {
	switch {
	case r.Shown(now):
		return "listed"
	case r.Waiting:
		return "waiting"
	default:
		return "expired"
	}
}

// answerRequest sends the terms as a proposal to the party that asked.
func (h *ORPHost) answerRequest(c *gin.Context) {
	_, dns := h.origin(c)
	var input struct {
		Terms map[string]any `json:"terms"`
		Note  string         `json:"note"`
	}
	ownerID, ok := h.requestCaller(c, dns, "offer", &input)
	if !ok {
		return
	}
	request, found, err := h.Entry.DB.ShownRequest(c.Request.Context(), c.Param("id"), h.now())
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	if !found {
		h.writeNoRequest(c, dns)
		return
	}
	h.sendAnswer(c, dns, ownerID, request, input.Terms, input.Note)
}

func (h *ORPHost) sendAnswer(c *gin.Context, dns, ownerID string, request database.Request, terms map[string]any, note string) {
	body := map[string]any{"terms": terms}
	if note != "" {
		body["note"] = note
	}
	party, id := orp.MemberParty(dns, ownerID), orp.NewMessageID()
	envelope, err := decodeObject(rawJSON(map[string]any{
		"orp": orp.Version, "type": "offer", "id": id, "ts": orp.Stamp(h.now()), "from": party, "to": request.Party,
		"body": body, "ext": map[string]any{requestExtension: request.ID},
	}))
	if err != nil {
		h.writeRequestError(c, dns, err)
		return
	}
	msg, problem, ok := orp.ParseEnvelope(envelope)
	if !ok {
		h.writeProblem(c, dns, party, id, problem, false)
		return
	}
	c.Set(envelopeKey, envelope)
	h.offer(c, dns, msg, orp.ContentHash(envelope), ownerID)
}

// answeredRequest is the request a proposal says it answers, if any.
func answeredRequest(c *gin.Context) string {
	value, _ := c.Get(envelopeKey)
	envelope, _ := value.(map[string]any)
	extensions, _ := envelope["ext"].(map[string]any)
	id, _ := extensions[requestExtension].(string)
	return id
}

var noRequestProblem = orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such request."}

func (h *ORPHost) writeNoRequest(c *gin.Context, dns string) {
	h.writeProblem(c, dns, "", "", noRequestProblem, false)
}

func (h *ORPHost) writeRequestError(c *gin.Context, dns string, err error) {
	problem := internalProblem()
	if errors.Is(err, database.ErrTooManyRequests) {
		problem = orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "The account already has 3 open requests. Close one first."}
	}
	h.writeProblem(c, dns, "", "", problem, false)
}

// requestQuestion is what the owner reads before a request is listed or
// renewed.
func requestQuestion(r database.Request) (approvalItem, error) {
	asked, err := decodeObject(r.Body)
	if err != nil {
		return approvalItem{}, err
	}
	return approvalItem{
		ID: r.ID, Kind: "request", Step: database.StepList, Title: titleOf(r.Body), Terms: r.Body, TermsHash: orp.ContentHash(asked),
		Reasons: []any{"step_ask"}, Since: orp.Stamp(r.AskedAt),
	}, nil
}
