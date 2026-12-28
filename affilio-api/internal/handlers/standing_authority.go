package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	standingAuthorityExt = "dev.allagio.standing-authority"
	warningExt           = "dev.allagio.warning"
)

var standingCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

func (h *HostedHandler) createStandingPolicy(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var p database.StandingPolicy
	err := c.ShouldBindJSON(&p)
	var id pgtype.UUID
	invalidGrant := id.Scan(p.AgentGrantID)
	if err != nil || invalidGrant != nil || p.ID != "" || p.Version != 0 || p.RevokedAt != nil ||
		len(p.Steps) != 1 || p.Steps[0] != "activate" || !orp.ValidCategories(p.Categories) ||
		!standingCurrency.MatchString(p.Currency) || p.PerDealMinor <= 0 ||
		p.PeriodCapMinor < p.PerDealMinor || (p.Period != "day" && p.Period != "month") ||
		!p.ExpiresAt.After(time.Now()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid standing authority policy"})
		return
	}
	err = h.DB.CreateStandingPolicy(c.Request.Context(), ownerFrom(c).ID, &p)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"error": "no active grant owned by you valid through expires_at"})
	case isUnique(err):
		c.JSON(http.StatusConflict, gin.H{"error": "revoke the previous policy for this grant before creating a new one"})
	case err != nil:
		c.Status(http.StatusInternalServerError)
	default:
		c.JSON(http.StatusCreated, p)
	}
}

func (h *HostedHandler) listStandingPolicies(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	rows, err := h.DB.ListStandingPolicies(c.Request.Context(), ownerFrom(c).ID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"policies": rows})
}

func (h *HostedHandler) revokeStandingPolicy(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id := c.Param("id")
	var parsed pgtype.UUID
	if err := parsed.Scan(id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	ok, err := h.DB.RevokeStandingPolicy(c.Request.Context(), ownerFrom(c).ID, id)
	switch {
	case err != nil:
		c.Status(http.StatusInternalServerError)
	case !ok:
		c.Status(http.StatusNotFound)
	default:
		c.Status(http.StatusNoContent)
	}
}

func spendingApproval(c *gin.Context, origin string, waiting map[string]any) {
	esc, _ := waiting["escalation"].(string)
	link := orp.ApproveURL(origin, esc)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusForbidden, gin.H{
		"reason": "owner_approval", "message": ownerApprovalMessage + " Review the deal at " + link,
		"owner_approval_url": link,
	})
}

// standingCommit finds the owner's spending policy for this agent. It covers a
// deal only when nothing but the payer's own ask is open, and never a limit
// the owner set in the permissions.
func (h *ORPHost) standingCommit(c *gin.Context, grant *database.AgentGrant, deal database.ORPDeal, waiting map[string]any, open []dealSide) (database.StandingCommit, bool, error) {
	if len(open) != 1 || open[0].Party != deal.AcceptorParty || grant.OwnerID != deal.AcceptorOwner || c.Query("terms_hash") != deal.TermsHash {
		return database.StandingCommit{}, false, nil
	}
	commit, scoped := marketingSpend(deal, waiting)
	if !scoped || commit.AmountMinor == 0 || !orp.ValidCategories(commit.Categories) {
		return database.StandingCommit{}, false, nil
	}
	p, err := h.Entry.DB.LoadPermissions(c.Request.Context(), grant.OwnerID, grant.ID)
	if err != nil || p.Modes.Accept != database.ModeAuto || p.Modes.Payout != database.ModeAuto || (p.Limits.Set() && open[0].overLimit()) {
		return database.StandingCommit{}, false, err
	}
	commit.GrantID, commit.OwnerID = grant.ID, grant.OwnerID
	return commit, true, nil
}

func marketingSpend(deal database.ORPDeal, waiting map[string]any) (database.StandingCommit, bool) {
	if len(deal.Parties) > 0 || deal.OfferID != "" || deal.OffererOwner == "" || deal.OffererOwner == deal.AcceptorOwner ||
		waiting["step"] != "accept" || waiting["party"] != deal.AcceptorParty {
		return database.StandingCommit{}, false
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return database.StandingCommit{}, false
	}
	currency, categories, amount, scoped := orp.MarketingExposure(terms)
	return database.StandingCommit{TermsHash: deal.TermsHash, Currency: currency, Categories: categories, AmountMinor: amount}, scoped
}

func (h *ORPHost) serveStandingReplay(c *gin.Context, dns, party string, grant *database.AgentGrant, deal database.ORPDeal) bool {
	if hash := c.Query("terms_hash"); hash == "" || hash != deal.TermsHash {
		return false
	}
	approval, err := h.Entry.DB.StandingApproval(c.Request.Context(), deal.ID, deal.TermsHash, grant.ID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return true
	}
	if approval == nil {
		return false
	}
	doc, err := h.dealMessage(dns, party, "", deal, h.now())
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return true
	}
	writeORP(c, http.StatusOK, doc, false)
	return true
}
