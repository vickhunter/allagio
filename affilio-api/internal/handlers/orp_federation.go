package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"
)

// fedFetch is the federation fetch seam. Tests stub it; production uses the
// SSRF-guarded readiness client.
type fedFetch func(ctx context.Context, method, rawURL string, payload []byte) (body string, status int, ok bool)

func defaultFedFetch(ctx context.Context, method, rawURL string, payload []byte) (string, int, bool) {
	e := &services.ReadinessEngine{}
	if method == http.MethodPost {
		return e.PostPublicJSON(ctx, rawURL, payload)
	}
	return e.FetchPublicPage(ctx, rawURL)
}

func (h *ORPHost) fedFetch() fedFetch {
	if h.FederationFetch != nil {
		return h.FederationFetch
	}
	return defaultFedFetch
}

// foreignGrant authenticates an envelope whose from is orp:<otherhost>/<x>.
// There is no bearer: the signature over the envelope is the credential, and
// the party's public keys are fetched from its home host's keys endpoint.
// A verified party gets a synthetic owner row so deals and spaces can point
// at it. handled is false when from is not a foreign party at all; a nil
// grant with handled true means the reply is already written.
func (h *ORPHost) foreignGrant(c *gin.Context, dns string, msg orp.Message, value any) (grant *database.AgentGrant, handled bool) {
	host, opaque, ok := orp.SplitParty(msg.From)
	if !ok || host == "" || host == dns {
		return nil, false
	}
	if !msg.HasSig {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "A foreign party must sign."}, false)
		return nil, true
	}
	raw, _, fetched := h.fedFetch()(c.Request.Context(), http.MethodGet, "https://"+host+"/orp/keys/"+opaque, nil)
	if !fetched {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The party's home host did not answer with keys."}, false)
		return nil, true
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The party's home host answered with no key set."}, false)
		return nil, true
	}
	var keys []map[string]any
	items, _ := doc["keys"].([]any)
	for _, item := range items {
		if key, isMap := item.(map[string]any); isMap {
			keys = append(keys, key)
		}
	}
	if _, verified := orp.VerifyEnvelopeSig(value, keys); !verified {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "bad_signature", Message: "sig does not verify against the party's home keys."}, false)
		return nil, true
	}
	ownerID, err := h.Entry.DB.EnsureFederatedOwner(c.Request.Context(), msg.From, host)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return nil, true
	}
	return &database.AgentGrant{OwnerID: ownerID, Join: true}, true
}

// relayedSteps are the steps an agent needs on its own before a message leaves
// for another host. An execute does not say whether it publishes or shares.
var relayedSteps = map[string][]string{
	"offer":   {database.StepPropose},
	"request": {database.StepPropose},
	"seat":    {database.StepPropose},
	"counter": {database.StepCounter},
	"accept":  {database.StepAccept},
	"space":   {database.StepList},
	"execute": {database.StepPlacementPublish, database.StepShare},
	"revoke":  {database.StepRevoke},
}

// refuseRelay applies the owner's choices to a message for another host. That
// host cannot ask this owner, so only what the agent may do alone goes out: an
// offer or a counter must also pass as an accept of its own terms, and money
// or terms this host cannot read never leave without a person.
func (h *ORPHost) refuseRelay(c *gin.Context, dns string, msg orp.Message, ownerID string) bool {
	steps, limited := relayedSteps[msg.Type]
	if !limited {
		return false
	}
	p, err := h.Entry.DB.LoadPermissions(c.Request.Context(), ownerID, agentID(c))
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return true
	}
	if p.Foreign {
		return false
	}
	alone := msg.Type != "accept"
	for _, step := range steps {
		alone = alone && p.Modes.Get(step) == database.ModeAuto
	}
	if terms, ok := msg.Body["terms"].(map[string]any); ok && alone {
		for _, role := range relayRoles(msg) {
			own, err := h.commitmentFor(c.Request.Context(), dealSide{Party: msg.From, OwnerID: ownerID, AgentID: agentID(c), Role: role}, terms)
			if err != nil {
				h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
				return true
			}
			alone = alone && !own.Off && !own.needsPerson() && own.Spend == nil
		}
	}
	if alone {
		return false
	}
	h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Your owner has to decide this, and a deal on another host cannot ask them yet."}, false)
	return true
}

// relayRoles are the roles the sender may hold. A counter does not say which
// side its sender is on, so it is checked as both.
func relayRoles(msg orp.Message) []string {
	parties, _ := msg.Body["parties"].([]any)
	for _, item := range parties {
		if party, _ := item.(map[string]any); party["id"] == msg.From {
			role, _ := party["role"].(string)
			return []string{role}
		}
	}
	if msg.Type == "counter" {
		return []string{"offerer", "acceptor"}
	}
	return []string{"offerer"}
}

// relayForeign forwards an envelope addressed to orp:<otherhost>/<x> to that
// host's ORP endpoint. The remote verifies the sender's signature, so only
// signed envelopes relay. The reply is relayed verbatim; the remote host owns
// the stored record.
func (h *ORPHost) relayForeign(c *gin.Context, dns string, msg orp.Message, toHost string, rawBody []byte) {
	if !msg.HasSig {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "A foreign party needs a signed envelope. Join again with key."}, false)
		return
	}
	raw, _, fetched := h.fedFetch()(c.Request.Context(), http.MethodGet, "https://"+toHost+"/.well-known/orp.json", nil)
	if !fetched {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The other host did not answer with a discovery document."}, false)
		return
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The other host answered with no discovery document."}, false)
		return
	}
	endpoint, _ := doc["endpoint"].(string)
	if !strings.HasPrefix(endpoint, "https://"+toHost+"/") {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The other host's endpoint is not on that host."}, false)
		return
	}
	resp, status, ok := h.fedFetch()(c.Request.Context(), http.MethodPost, endpoint, rawBody)
	if !ok && status == 0 {
		h.writeProblem(c, dns, msg.From, msg.ID, orp.Problem{Status: http.StatusBadGateway, Code: "unreachable_host", Message: "The other host did not answer."}, false)
		return
	}
	writeORPBytes(c, status, []byte(resp))
}
