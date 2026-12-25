package handlers

import (
	"net/http"
	"net/url"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

// memberView is one owner row of the signed-in person's account: the agent's
// party, and the site or product that goes with it.
type memberView struct {
	OwnerID   string `json:"owner_id"`
	Party     string `json:"party"`
	Name      string `json:"name"`
	Publisher bool   `json:"publisher"`
	Maker     bool   `json:"maker"`
	Current   bool   `json:"current"`
}

func (h *HostedHandler) members(c *gin.Context) ([]database.Owner, error) {
	return h.DB.AccountOwners(c.Request.Context(), ownerFrom(c).ID)
}

// actFor makes the rest of the request act for one owner row of the account.
func actFor(c *gin.Context, member database.Owner) {
	member.CSRF = ownerFrom(c).CSRF
	c.Set("owner", &member)
}

// actForMember picks the owner row of the account that holds the item a
// request names. It answers the request when none does.
func (h *HostedHandler) actForMember(c *gin.Context, holds func(ownerID string) (bool, error)) bool {
	members, err := h.members(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return false
	}
	for _, member := range members {
		held, err := holds(member.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return false
		}
		if held {
			actFor(c, member)
			return true
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
	return false
}

func (h *HostedHandler) host() string {
	base, err := url.Parse(h.BaseURL)
	if err != nil {
		return ""
	}
	return base.Host
}

func (h *HostedHandler) memberViews(c *gin.Context) ([]memberView, error) {
	members, err := h.members(c)
	if err != nil {
		return nil, err
	}
	dns, current := h.host(), ownerFrom(c).ID
	views := make([]memberView, 0, len(members))
	for _, member := range members {
		views = append(views, memberView{
			OwnerID: member.ID, Party: orp.MemberParty(dns, member.ID), Name: member.Name,
			Publisher: member.SiteID != "", Maker: member.MakerID != "", Current: member.ID == current,
		})
	}
	return views, nil
}

// switchMember shows the site, product and payout pages of another owner row
// of the same account.
func (h *HostedHandler) switchMember(c *gin.Context) {
	var body struct {
		OwnerID string `json:"owner_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.OwnerID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"reason": "invalid", "field": "owner_id"})
		return
	}
	cookie, err := c.Cookie(h.cookieName())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"reason": "unauthorized"})
		return
	}
	switched, err := h.DB.SwitchOwnerSession(c.Request.Context(), services.HashAPIKey(cookie), body.OwnerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if !switched {
		c.JSON(http.StatusNotFound, gin.H{"reason": "not_found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"owner_id": body.OwnerID})
}

const ownDealMsg = "One person holds both of these accounts. Nobody can make a deal with themselves."

func ownDealProblem() orp.Problem {
	return orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: ownDealMsg}
}

// refuseOwnDeal answers a sender who would deal with another account of the
// same person.
func (h *ORPHost) refuseOwnDeal(c *gin.Context, dns string, msg orp.Message, hash, ownerID string, others ...string) bool {
	own, err := h.Entry.DB.HoldsAnother(c.Request.Context(), ownerID, others)
	if err != nil {
		h.failOpen(c, dns, msg, internalProblem())
		return true
	}
	if own {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, ownDealProblem()), database.ORPEffect{})
	}
	return own
}

func dealOwners(deal database.ORPDeal) []string {
	if len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		return []string{deal.OffererOwner, deal.AcceptorOwner}
	}
	seats := mustMany(deal).Seats
	owners := make([]string, 0, len(seats))
	for _, seat := range seats {
		owners = append(owners, seat.Owner)
	}
	return owners
}

// memberOf finds the owner row of a signed-in person's account that has this
// id. It is nil when the id belongs to someone else.
func (h *ORPHost) memberOf(c *gin.Context, owner *database.Owner, ownerID string) (*database.Owner, error) {
	members, err := h.Entry.DB.AccountOwners(c.Request.Context(), owner.ID)
	if err != nil {
		return nil, err
	}
	for i := range members {
		if members[i].ID == ownerID {
			members[i].CSRF = owner.CSRF
			return &members[i], nil
		}
	}
	return nil, nil
}
