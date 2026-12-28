package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/chainpay"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

// ORPHost is the hosted ORP thin layer. It speaks 0.3 and, for many-party
// deals, 0.4. It serves discovery, the protocol text, the schemas, a
// credential-free suggest (with optional join), and a test-mode offer,
// accept, activate, and proof. A 0.3 deal stays awaiting until a party calls
// POST /orp/deals/:id/activate. A 0.4 deal becomes active when every required
// party has signed. The host does not hold money. The discovery name is
// "In testing". This layer claims no conformance level. DCP v0.1 stays the
// live affiliate path. CLAIMS_CHECK is only reported.
type ORPHost struct {
	Entry          *AgentEntry
	SuggestLimiter *IPRateLimiter
	// SlotLimiter limits how often one address loads slots and counts opens.
	SlotLimiter    *IPRateLimiter
	MessageLimiter *IPRateLimiter
	// ValidateLimiter caps POST /orp/validate per address. Nil skips the cap.
	// Production uses the same 30-per-minute window as suggest.
	ValidateLimiter *IPRateLimiter
	Now             func() time.Time
	// FetchPage fetches a public page for space marker verification. Nil uses
	// the SSRF-guarded readiness fetcher.
	FetchPage func(ctx context.Context, rawURL string) (body string, ok bool)
	// FetchProof fetches a proof_url page for obligation verification. Nil
	// uses the SSRF-guarded readiness fetcher.
	FetchProof func(ctx context.Context, rawURL string) (body string, status int, ok bool)
	// FederationFetch is the host-to-host fetch seam (discovery, keys, relay).
	// Nil uses the SSRF-guarded readiness client.
	FederationFetch fedFetch
	// Signer signs host-issued records (the deal certificate). Nil disables
	// signing: discovery publishes no keys and the certificate endpoint is 503.
	Signer *orp.Signer
	// Chain reads chain rails for dev.allagio.settle-chain. Nil records a
	// reported ref without reading the chain.
	Chain    *chainpay.Verifier
	visitors visitorSet
}

// Mount registers the ORP routes. POST /orp is the message endpoint.
func (h *ORPHost) Mount(r gin.IRouter) {
	r.GET("/.well-known/orp.json", h.Discovery)
	r.POST("/orp", h.Envelope)
	r.POST("/orp/validate", h.Validate)
	r.POST("/orp/suggest", h.Suggest)
	r.POST(MonetizationSuggestPath, h.Monetize)
	r.POST("/orp/join", h.Join)
	r.GET("/orp/keys/:opaque", h.PartyKeysEndpoint)
	r.GET("/orp/deals/:id/certificate", h.DealCertificate)
	r.GET("/orp/payouts/:id", h.Payout)
	r.POST("/orp/payouts/:id/sent", h.PayoutSent)
	r.POST("/v1/party-claims", h.PartyClaim)
	r.GET("/claim/:code", h.ClaimPage)
	r.POST("/claim/:code", h.ClaimPost)
	r.GET("/orp/spec", h.Spec)
	r.GET("/orp/gaps", h.Gaps)
	r.GET("/orp/schemas", h.SchemaIndex)
	r.GET("/orp/schemas/*name", h.Schema)
	r.GET("/orp/examples", h.ExampleIndex)
	r.GET("/orp/examples/*name", h.Example)
	mountORPDeals(h, r)
}

func (h *ORPHost) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *ORPHost) origin(c *gin.Context) (origin, dns string) {
	scheme := "http"
	if c.Request != nil && c.Request.TLS != nil {
		scheme = "https"
	}
	host := ""
	base := ""
	if c.Request != nil {
		host = c.Request.Host
	}
	if h.Entry != nil {
		base = h.Entry.BaseURL
	}
	return orp.Origin(base, scheme, host)
}

func (h *ORPHost) claimsMode() string {
	if h.Entry == nil {
		return ""
	}
	return h.Entry.ClaimsCheck
}

// Discovery is GET /.well-known/orp.json. It requires no credential.
func (h *ORPHost) Discovery(c *gin.Context) {
	origin, dns := h.origin(c)
	if h.Signer != nil {
		writeORP(c, http.StatusOK, orp.DiscoveryDocument(origin, dns, h.claimsMode(), h.Signer.PublicJWK()), true)
		return
	}
	writeORP(c, http.StatusOK, orp.DiscoveryDocument(origin, dns, h.claimsMode()), true)
}

// Validate is POST /orp/validate. It checks one envelope with the protocol
// schema checker and returns. It does not authenticate, and it does not
// write a row or log the body.
func (h *ORPHost) Validate(c *gin.Context) {
	if h.ValidateLimiter != nil && !h.ValidateLimiter.Allow(h.clientIP(c)) {
		_, dns := h.origin(c)
		h.writeProblem(c, dns, "", "", rateLimited("Too many validate calls from this address."), false)
		return
	}
	body, problem, ok := readORPBody(c)
	if !ok {
		writeValidateErrors(c, []orp.FieldError{{Path: "/", Message: problem.Message}}, false)
		return
	}
	value, problem, ok := orp.DecodeJSON(body)
	if !ok {
		path := "/"
		if problem.Field != "" {
			path = problem.Field
		}
		writeValidateErrors(c, []orp.FieldError{{Path: path, Message: problem.Message}}, false)
		return
	}
	if err := orp.ValidateMessage(value); err != nil {
		writeValidateErrors(c, orp.AsFieldErrors(err), orp.ErrorsTruncated(err))
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"valid": true})
}

func writeValidateErrors(c *gin.Context, errors []orp.FieldError, truncated bool) {
	if errors == nil {
		errors = []orp.FieldError{}
	}
	body := gin.H{"errors": errors}
	if truncated {
		body["truncated"] = true
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusUnprocessableEntity, body)
}

type draftSearch struct {
	text   string
	browse bool
}

func searchDraft(text string) draftSearch {
	return draftSearch{text: services.StripDraftPII(text), browse: strings.TrimSpace(text) == ""}
}

func (s draftSearch) rank(listings []orp.Listing, limit int) []any {
	// Rank treats an empty query as a request to browse all listings.
	if s.text == "" && !s.browse {
		return []any{}
	}
	return orp.Rank(s.text, listings, limit)
}

// Suggest is POST /orp/suggest. One call returns pitches and, when join is
// present, the same bearer POST /v1/agent-tokens would mint. The draft is
// not stored.
func (h *ORPHost) Suggest(c *gin.Context) {
	origin, dns := h.origin(c)
	body, problem, ok := readORPBody(c)
	if !ok {
		h.writeProblem(c, dns, "", "", problem, true)
		return
	}
	if h.SuggestLimiter != nil && !h.SuggestLimiter.Allow(h.clientIP(c)) {
		h.writeProblem(c, dns, "", "", rateLimited("Too many suggest calls from this address."), true)
		return
	}
	value, problem, ok := orp.DecodeJSON(body)
	if !ok {
		h.writeProblem(c, dns, "", "", problem, true)
		return
	}
	req, problem, ok := orp.ParseSuggest(value)
	if !ok {
		h.writeProblem(c, dns, "", "", problem, true)
		return
	}
	if namesBearerScheme(c) {
		grant, ok := h.bearer(c, dns)
		if !ok {
			return
		}
		if problem, refused := h.matchProblem(c, grant.OwnerID); refused {
			h.writeProblem(c, dns, "", "", problem, true)
			return
		}
	}
	rows, err := h.candidates(c)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), true)
		return
	}
	search := searchDraft(req.Text)
	if req.AllowsAffiliate() {
		products, productErr := h.productCandidates(c, search.text)
		if productErr != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), true)
			return
		}
		rows = append(rows, products...)
	}
	var joined map[string]any
	if req.HasJoin {
		joined, problem, _, ok = h.joinParty(c, origin, dns, req.Join)
		if !ok {
			if problem.Code == "join_key_scope" {
				h.writeJoinProblem(c, joinProblemStatus(problem), []orp.JoinFailure{orp.JoinFailureFromProblem(problem)})
				return
			}
			if orp.IsJoinCode(problem.Code) {
				problem = orp.Invalid(problem.Message, problem.Field)
			}
			h.writeProblem(c, dns, "", "", problem, true)
			return
		}
	}
	listings, err := h.offerListings(c, req)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), true)
		return
	}
	spaces, err := h.spaceListings(c, req, "locator")
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), true)
		return
	}
	listings = append(listings, spaces...)
	empty := "filtered"
	if req.AllowsAffiliate() {
		listings = append(listings, orp.CatalogListings(dns, rows)...)
		empty = "no_match"
	}
	items := search.rank(listings, req.Limit)
	writeORP(c, http.StatusOK, orp.SuggestResponse(origin, items, empty, joined), true)
}

// Join is POST /orp/join. An empty object is a complete request.
func (h *ORPHost) Join(c *gin.Context) {
	origin, dns := h.origin(c)
	body, problem, ok := readORPBody(c)
	if !ok {
		h.writeJoinProblem(c, http.StatusBadRequest, []orp.JoinFailure{orp.JoinFailureFromProblem(problem)})
		return
	}
	value, problem, ok := orp.DecodeJSON(body)
	if !ok {
		h.writeJoinProblem(c, http.StatusBadRequest, []orp.JoinFailure{orp.JoinFailureFromProblem(problem)})
		return
	}
	req, failures := orp.CollectJoin(value, "")
	if len(failures) > 0 {
		h.writeJoinProblem(c, http.StatusBadRequest, failures)
		return
	}
	joined, problem, reused, ok := h.joinParty(c, origin, dns, req)
	if !ok {
		if orp.IsJoinCode(problem.Code) {
			h.writeJoinProblem(c, joinProblemStatus(problem), []orp.JoinFailure{orp.JoinFailureFromProblem(problem)})
			return
		}
		h.writeProblem(c, dns, "", "", problem, true)
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	writeORP(c, status, joined, true)
}

// PartyKeysEndpoint is GET /orp/keys/<opaque>. It serves the JWK set a party
// registered at join. A party with no keys is a 404.
func (h *ORPHost) PartyKeysEndpoint(c *gin.Context) {
	opaque := c.Param("opaque")
	if h.Entry == nil || h.Entry.DB == nil || opaque == "" {
		writeORP(c, http.StatusNotFound, map[string]any{"error": "not_found"}, false)
		return
	}
	keys, err := h.Entry.DB.PartyKeys(c.Request.Context(), opaque)
	if err != nil || len(keys) == 0 {
		writeORP(c, http.StatusNotFound, map[string]any{"error": "not_found"}, false)
		return
	}
	writeORP(c, http.StatusOK, map[string]any{"keys": keys}, false)
}

// Envelope is POST /orp. A #68-shaped body is invalid_message before any
// credential check and before any write. A standing accept opens a test deal
// in awaiting. A directed offer opens proposed, and the counterparty accept
// stores awaiting. Activate is the only step from awaiting to active.
// Execute on a deal that is not active is state_conflict.
// This host does not hold money.
func (h *ORPHost) Envelope(c *gin.Context) {
	_, dns := h.origin(c)
	body, problem, ok := readORPBody(c)
	if !ok {
		h.writeProblem(c, dns, "", "", problem, false)
		return
	}
	value, problem, ok := orp.DecodeJSON(body)
	if !ok {
		h.writeProblem(c, dns, "", "", problem, false)
		return
	}
	msg, problem, ok := orp.ParseEnvelope(value)
	if !ok {
		if sniffedORP(value) == orp.Version04 {
			if problem.Status == 0 {
				problem.Status = http.StatusBadRequest
			}
			doc := orp.ErrorDocument(dns, "", "", problem, h.now())
			doc["orp"] = orp.Version04
			writeORP(c, problem.Status, doc, false)
			return
		}
		h.writeProblem(c, dns, "", "", problem, false)
		return
	}
	var grant *database.AgentGrant
	local := false
	grant, err := h.Entry.DealGrant(c)
	if errors.Is(err, database.ErrDealsScope) {
		h.writeProblem(c, dns, msg.From, msg.ID, dealsNotAllowed, false)
		return
	}
	if err != nil {
		foreign, handled := h.foreignGrant(c, dns, msg, value)
		if !handled {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "No credential or a bad credential. If the bearer ran out, ask the person who owns the account to let you back in."}, false)
			return
		}
		if foreign == nil {
			return
		}
		grant = foreign
	} else {
		local = true
		if msg.From != orp.MemberParty(dns, grant.OwnerID) {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "from does not match the credential."}, false)
			return
		}
	}
	c.Set(agentIDKey, grant.ID)
	c.Set(envelopeKey, value)
	hash := orp.ContentHash(value)
	if h.seen(c, dns, msg, hash) {
		return
	}
	if local && (msg.HasSig || orp.SignedType(msg.Type)) {
		keys, err := h.Entry.DB.PartyKeys(c.Request.Context(), grant.OwnerID)
		if err != nil {
			h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
			return
		}
		if msg.HasSig {
			if len(keys) == 0 {
				h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "bad_signature", Message: "This party has no registered key. Join again with key to send signed envelopes."}, false)
				return
			}
			if _, ok := orp.VerifyEnvelopeSig(value, keys); !ok {
				h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "bad_signature", Message: "sig does not verify against the party key."}, false)
				return
			}
		} else if len(keys) > 0 {
			h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "This party registered a key, so " + msg.Type + " must carry sig. Only the agent that holds the key can send it."}, false)
			return
		}
	}
	if problem, stale := orp.ClockProblem(msg.TS, h.now()); stale {
		h.writeProblem(c, dns, msg.From, msg.ID, problem, false)
		return
	}
	if h.MessageLimiter != nil && !h.MessageLimiter.Allow(grant.OwnerID) {
		h.writeProblem(c, dns, msg.From, msg.ID, rateLimited("Too many messages from this party."), false)
		return
	}
	if local && msg.Type == "discover" {
		if problem, refused := h.matchProblem(c, grant.OwnerID); refused {
			if problem.Retryable {
				h.writeProblem(c, dns, msg.From, msg.ID, problem, false)
			} else {
				h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, problem), database.ORPEffect{})
			}
			return
		}
	}
	if local && msg.Type == "decline" && h.refuseDecline(c, dns, msg, hash, grant.OwnerID) {
		return
	}
	if toHost, _, ok := orp.SplitParty(msg.To); ok && toHost != dns {
		if h.refuseRelay(c, dns, msg, grant.OwnerID) {
			return
		}
		h.relayForeign(c, dns, msg, toHost, body)
		return
	}
	switch {
	case msg.Type == "hello":
		h.finish(c, msg, hash, http.StatusOK, orp.HelloReplyFor(msg.ORP, dns, msg.From, msg.ID, msg.From, h.claimsMode(), h.now()), database.ORPEffect{})
	case msg.Type == "discover":
		h.discover(c, dns, msg, hash)
	case msg.Type == "space":
		h.space(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "request":
		h.request(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "offer":
		h.offer(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "accept":
		h.accept(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "counter":
		extensions, _ := value.(map[string]any)["ext"].(map[string]any)
		base, _ := extensions[counterBaseExtension].(string)
		h.counter(c, dns, msg, hash, grant.OwnerID, base)
	case msg.Type == "execute":
		h.execute(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "leave":
		h.leave04(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "seat":
		h.seat04(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "decline":
		h.decline(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "revoke":
		h.revoke(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "dispute":
		h.dispute(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "payout":
		h.payout(c, dns, msg, hash, grant.OwnerID)
	case msg.Type == "reputation":
		h.reputation(c, dns, msg, hash)
	case msg.Type == "receipt":
		h.receipt(c, dns, msg, hash, grant.OwnerID)
	case orp.IsHostOnly(msg.Type):
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.HostOnly()), database.ORPEffect{})
	default:
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.RefusesDeal()), database.ORPEffect{})
	}
}

func (h *ORPHost) matchProblem(c *gin.Context, ownerID string) (orp.Problem, bool) {
	mode, err := h.modeFor(c, ownerID, database.StepOfferMatch)
	if err != nil {
		return internalProblem(), true
	}
	if mode == database.ModeOff {
		// Matching is a host choice outside the ORP step enum.
		return stepOff("", stepOffMessage(database.StepOfferMatch)), true
	}
	return orp.Problem{}, false
}

func (h *ORPHost) discover(c *gin.Context, dns string, msg orp.Message, hash string) {
	want, _ := msg.Body["want"].(string)
	if want == "spaces" {
		h.discoverSpaces(c, dns, msg, hash)
		return
	}
	rows, err := h.candidates(c)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	text, limit := orp.DiscoverHaystack(msg.Body)
	listings, err := h.offerListings(c, orp.SuggestRequest{})
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if text != "" {
		priced := slices.DeleteFunc(rows, func(row orp.Candidate) bool { return !row.HasPrice() })
		listings = append(listings, orp.CatalogListings(dns, priced)...)
	}
	items := searchDraft(text).rank(listings, limit)
	empty := ""
	if len(items) == 0 {
		empty = "no_match"
	}
	doc := orp.ResultsReply(dns, msg.From, msg.ID, items, empty, h.now())
	if msg.ORP == orp.Version04 {
		doc["orp"] = orp.Version04
	}
	h.finish(c, msg, hash, http.StatusOK, doc, database.ORPEffect{})
}

// catalogPoolSize is how many listed maker offers, and how many curated
// programs, one search reads.
const catalogPoolSize = 1000

func (h *ORPHost) candidates(c *gin.Context) ([]orp.Candidate, error) {
	if h.Entry == nil || h.Entry.DB == nil {
		return nil, errors.New("no database")
	}
	rows, err := h.Entry.DB.ListSuggestCandidates(c.Request.Context(), catalogPoolSize)
	if err != nil {
		return nil, err
	}
	out := make([]orp.Candidate, len(rows))
	for i, row := range rows {
		out[i] = orp.Candidate{
			ID:              row.ID,
			Source:          row.Source,
			Name:            row.Name,
			Company:         row.Company,
			Blurb:           row.Blurb,
			Website:         row.Website,
			Keywords:        row.Keywords,
			Category:        row.Category,
			CommissionUnit:  row.CommissionUnit,
			CommissionType:  row.CommissionType,
			CommissionValue: row.CommissionValue,
			Currency:        row.Currency,
			CookieDays:      row.CookieDays,
			PublishedPrice:  row.CommissionText,
		}
	}
	return out, nil
}

func (h *ORPHost) productCandidates(c *gin.Context, text string) ([]orp.Candidate, error) {
	if h.Entry == nil || h.Entry.DB == nil {
		return nil, nil
	}
	rows, err := h.Entry.DB.ListSuggestProducts(c.Request.Context(), text)
	if err != nil {
		return nil, err
	}
	out := make([]orp.Candidate, len(rows))
	for i, row := range rows {
		out[i] = orp.Candidate{
			ID: row.ID, Source: row.Source, Name: row.Name, Blurb: row.Blurb,
			Website: row.Website, Keywords: row.Keywords, Category: row.Category,
			OwnerID: row.OwnerID,
		}
	}
	return out, nil
}

// joinParty reuses the bearer party when Authorization already names one.
// The same token and the same join return that party. A bearer that does not
// name a party does not mint. The returned bool is reused.
func (h *ORPHost) joinParty(c *gin.Context, origin, dns string, req orp.JoinRequest) (map[string]any, orp.Problem, bool, bool) {
	if raw, _ := presentedBearer(c); h.Entry != nil && namesBearerScheme(c) {
		grant, err := h.Entry.DealGrant(c)
		if errors.Is(err, database.ErrDealsScope) && req.Key == nil {
			return nil, dealsNotAllowed, false, false
		}
		if err != nil || grant == nil || grant.OwnerID == "" || req.Key != nil && !grant.Join {
			if req.Key != nil && h.nonJoinBearer(c) {
				return nil, orp.Problem{
					Status:  http.StatusForbidden,
					Code:    "join_key_scope",
					Field:   "Authorization",
					Message: "A first signing key needs a join-scope token. This bearer has another scope, so that scope wins and this join does not bind a key.",
				}, false, false
			}
			return nil, orp.Problem{
				Status:  http.StatusBadRequest,
				Code:    "join_bearer_unknown",
				Field:   "Authorization",
				Message: "The bearer does not name a party, so this join does not mint one. The bearer wins: omit Authorization to mint a new party. If the bearer ran out, ask the person who owns the account to let you back in.",
			}, false, false
		}
		if req.Key != nil {
			problem, bound := h.bindPartyKey(c, grant.OwnerID, req.Key)
			if !bound {
				return nil, problem, false, false
			}
		}
		return orp.JoinResponse(origin, dns, grant.OwnerID, raw), orp.Problem{}, true, true
	}
	joined, problem, ok := h.mint(c, origin, dns, req.AgentName, req.Key)
	return joined, problem, false, ok
}

func (h *ORPHost) bindPartyKey(c *gin.Context, ownerID string, key map[string]any) (orp.Problem, bool) {
	if h.Entry == nil || h.Entry.DB == nil {
		return internalProblem(), false
	}
	outcome, err := h.Entry.DB.BindFirstPartyKey(c.Request.Context(), ownerID, key)
	if err != nil {
		return internalProblem(), false
	}
	switch outcome {
	case "inserted", "matched":
		return orp.Problem{}, true
	case "held":
		return orp.Problem{
			Status:  http.StatusBadRequest,
			Code:    "join_key_held",
			Field:   "/key",
			Message: "This party already registered a key, so that key wins. This join does not replace it and does not mint a second party.",
		}, false
	default:
		return internalProblem(), false
	}
}

// nonJoinBearer reports a bearer that names an account but is not a
// join-scope token. A join token is handled before this runs.
func (h *ORPHost) nonJoinBearer(c *gin.Context) bool {
	raw, ok := presentedBearer(c)
	if !ok || h.Entry == nil || h.Entry.DB == nil {
		return false
	}
	grant, err := h.Entry.DB.ResolveBearer(c.Request.Context(), services.HashAPIKey(raw), raw, h.Entry.mcpResource(c))
	return err == nil && grant != nil && !grant.Join
}

func (h *ORPHost) mint(c *gin.Context, origin, dns, agentName string, partyKey map[string]any) (map[string]any, orp.Problem, bool) {
	name := agentName
	if name == "" {
		var err error
		name, err = newAgentHandle()
		if err != nil {
			return nil, internalProblem(), false
		}
	}
	raw, issued, status, message := h.Entry.MintJoin(c, name, partyKey)
	if status == http.StatusTooManyRequests {
		problem := rateLimited(message)
		if message == TokenMintDailyLimit {
			problem.RetryAfter = 0
		}
		return nil, problem, false
	}
	if status == http.StatusForbidden {
		return nil, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "loopback host is not accepted from this client"}, false
	}
	if status != 0 {
		return nil, internalProblem(), false
	}
	return orp.JoinResponse(origin, dns, issued.OwnerID, raw), orp.Problem{}, true
}

func (h *ORPHost) clientIP(c *gin.Context) string {
	if h.Entry == nil {
		return ""
	}
	return h.Entry.joinClientIP(c)
}

func joinProblemStatus(problem orp.Problem) int {
	if problem.Status != 0 {
		return problem.Status
	}
	return http.StatusBadRequest
}

func (h *ORPHost) writeJoinProblem(c *gin.Context, status int, failures []orp.JoinFailure) {
	if status == 0 {
		status = http.StatusBadRequest
	}
	doc := orp.JoinProblemDocument(failures)
	doc["status"] = status
	raw, err := json.Marshal(doc)
	if err != nil {
		raw = []byte(`{"type":"https://allagio.dev/problems/join","title":"The join request is not valid.","status":500}`)
		c.Data(http.StatusInternalServerError, "application/problem+json", raw)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Access-Control-Allow-Origin", "*")
	c.Data(status, "application/problem+json", raw)
}

func (h *ORPHost) writeProblem(c *gin.Context, dns, to, re string, problem orp.Problem, cors bool) {
	if problem.Status == 0 {
		problem.Status = http.StatusBadRequest
	}
	if problem.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(problem.RetryAfter))
	}
	doc := orp.ErrorDocument(dns, to, re, problem, h.now())
	if strings.Contains(problem.Message, "ORP 0.4.") {
		doc["orp"] = orp.Version04
	}
	writeORP(c, problem.Status, doc, cors)
}

func readORPBody(c *gin.Context) ([]byte, orp.Problem, bool) {
	if c.Request.Body == nil {
		return []byte("{}"), orp.Problem{}, true
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, orp.MaxBodyBytes+1))
	if err != nil {
		return nil, orp.Invalid("The body is not JSON.", ""), false
	}
	if len(body) > orp.MaxBodyBytes {
		return nil, orp.Invalid("The body is over 64 KiB.", ""), false
	}
	return body, orp.Problem{}, true
}

func writeORP(c *gin.Context, status int, doc any, cors bool) {
	c.Header("Cache-Control", "no-store")
	if cors {
		c.Header("Access-Control-Allow-Origin", "*")
	}
	c.JSON(status, doc)
}

func sniffedORP(value any) string {
	obj, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	version, _ := obj["orp"].(string)
	return version
}

func obligorBy(deal database.ORPDeal, by string) string {
	if strings.HasPrefix(by, "orp:") {
		return by
	}
	doc, err := orp.DecodeMany(deal.Parties)
	if err != nil {
		return ""
	}
	for _, seat := range doc.Seats {
		if seat.Role == by {
			return seat.ID
		}
	}
	return ""
}

func rateLimited(message string) orp.Problem {
	return orp.Problem{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: message, RetryAfter: 60}
}

func internalProblem() orp.Problem {
	return orp.Problem{Status: http.StatusInternalServerError, Code: "internal", Message: "The host could not complete this call.", Retryable: true}
}
