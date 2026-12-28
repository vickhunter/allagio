package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

// ownerRequest is what the owner sees of a request their agent made.
type ownerRequest struct {
	ID        string          `json:"id"`
	OwnerID   string          `json:"owner_id"`
	Asks      json.RawMessage `json:"asks"`
	Status    string          `json:"status"`
	Waiting   bool            `json:"waiting"`
	ExpiresAt *time.Time      `json:"expires_at,omitempty"`
	Answers   []ownerDeal     `json:"answers"`
}

// ownerRequests lists the requests of every agent in the account, those that
// are no longer shown last.
func (h *HostedHandler) ownerRequests(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	now, out := time.Now(), []ownerRequest{}
	for _, member := range members {
		requests, err := h.DB.RequestsByOwner(c.Request.Context(), member.ID)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		for _, request := range requests {
			answers, err := h.requestAnswers(c, request)
			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}
			out = append(out, ownerRequest{
				ID: request.ID, OwnerID: member.ID, Asks: request.Body, Status: requestStatus(request, now),
				Waiting: request.Waiting, ExpiresAt: request.ExpiresAt, Answers: answers,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b ownerRequest) int {
		switch {
		case (a.Status == "expired") == (b.Status == "expired"):
			return 0
		case a.Status == "expired":
			return 1
		default:
			return -1
		}
	})
	c.JSON(http.StatusOK, gin.H{"requests": out})
}

func (h *HostedHandler) requestAnswers(c *gin.Context, request database.Request) ([]ownerDeal, error) {
	answers := make([]ownerDeal, 0, len(request.Answers))
	if len(request.Answers) == 0 {
		return answers, nil
	}
	deals, err := h.DB.ListRequestDeals(c.Request.Context(), request.ID)
	if err != nil {
		return nil, err
	}
	for _, deal := range deals {
		view := ownerDealView(deal, request.OwnerID, h.host())
		view.Confirm = h.Deals.ownerConfirmations(deal, request.OwnerID)
		answers = append(answers, view)
	}
	return answers, nil
}

func (h *HostedHandler) closeOwnerRequest(c *gin.Context) {
	h.changeOwnerRequest(c, func(ownerID string) (bool, error) {
		return h.DB.CloseRequest(c.Request.Context(), ownerID, c.Param("id"), time.Now().UTC())
	})
}

// renewOwnerRequest shows a request for another 30 days. The owner asks for it
// in person, so nothing waits for a yes.
func (h *HostedHandler) renewOwnerRequest(c *gin.Context) {
	h.changeOwnerRequest(c, func(ownerID string) (bool, error) {
		return h.DB.RenewRequest(c.Request.Context(), ownerID, "", c.Param("id"), false, time.Now().UTC())
	})
}

// changeOwnerRequest changes the request for the owner row of the account that
// holds it.
func (h *HostedHandler) changeOwnerRequest(c *gin.Context, change func(ownerID string) (bool, error)) {
	members, err := h.members(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	for _, member := range members {
		changed, err := change(member.ID)
		switch {
		case errors.Is(err, database.ErrTooManyRequests):
			c.JSON(http.StatusConflict, gin.H{"error": "You already look for three things. Take one down first."})
			return
		case err != nil:
			c.Status(http.StatusInternalServerError)
			return
		case changed:
			c.JSON(http.StatusOK, gin.H{"ok": true})
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "This request is no longer there."})
}
