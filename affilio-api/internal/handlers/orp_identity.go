package handlers

import (
	"net/http"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

func (h *AgentEntry) orpClientIdentity(c *gin.Context) database.ORPClientIdentity {
	var identity database.ORPClientIdentity
	if header := strings.TrimSpace(h.TrustedPlatform); header != "" {
		if ip := rightmostForwardedIP(c.GetHeader(header)); ip != "" {
			identity.IPHash = h.clientAddressHash(ip)
		}
	}
	if ua := strings.ToLower(strings.TrimSpace(c.Request.UserAgent())); ua != "" && declaredAgent(ua, c.Request.Header) {
		identity.AgentHash = h.clientAddressHash("orp-agent:" + ua)
	}
	if raw, ok := presentedBearer(c); ok {
		if grant, err := h.DB.ResolveBearer(c.Request.Context(), services.HashAPIKey(raw), raw, h.mcpResource(c)); err == nil {
			identity.OwnerID = grant.OwnerID
		}
	}
	return identity
}

func (h *ORPHost) selfDealProblem(c *gin.Context, owners ...string) orp.Problem {
	same, err := h.Entry.DB.ORPPartiesShareActor(c.Request.Context(), owners)
	if err != nil {
		return internalProblem()
	}
	if same {
		return orp.Problem{Status: http.StatusConflict, Code: "dev.allagio.self-deal", Message: "Deal parties must not share an owner or token lineage."}
	}
	return orp.Problem{}
}

func (h *ORPHost) refuseSelfDeal(c *gin.Context, dns string, msg orp.Message, hash string, owners ...string) bool {
	problem := h.selfDealProblem(c, owners...)
	if problem.Code == "" {
		return false
	}
	if problem.Code == "internal" {
		h.failOpen(c, dns, msg, problem)
	} else {
		h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, problem), database.ORPEffect{})
	}
	return true
}
