package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const disputeTimeout = 14 * 24 * time.Hour

func (h *ORPHost) expireOwnerDisputes(c *gin.Context, dns, ownerID string) error {
	ctx := c.Request.Context()
	for {
		ids, err := h.Entry.DB.ExpiredORPDisputes(ctx, ownerID, h.now().Add(-disputeTimeout))
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			deal, found, err := h.Entry.DB.GetORPDeal(ctx, id)
			if err != nil {
				return err
			}
			if found {
				if _, err := h.expireDispute(c, dns, deal); err != nil {
					return err
				}
			}
		}
	}
}

func (h *ORPHost) expireDispute(c *gin.Context, dns string, deal database.ORPDeal) (database.ORPDeal, error) {
	now := h.now()
	cutoff := now.Add(-disputeTimeout)
	if deal.State != "disputed" || deal.UpdatedAt.After(cutoff) {
		return deal, nil
	}
	ctx := c.Request.Context()
	effect := h.moveDeal(&deal, "active", []string{"disputed"}, now)
	effect.DisputeCutoff = cutoff
	id := orp.NewMessageID()
	host := orp.HostParty(dns)
	version := orp.Version
	if len(deal.Parties) > 0 && string(deal.Parties) != "null" {
		version = orp.Version04
	}
	// A dispute can only open on an active deal. Timeout restores it without
	// changing the obligations or deciding the merits of either party's claim.
	raw, err := json.Marshal(map[string]any{
		"orp": version, "type": "dispute", "id": id, "deal": deal.ID, "from": host,
		"ts": orp.Stamp(now), "body": map[string]any{
			"action": "resolve", "dispute": deal.ID,
			"resolution": map[string]any{"outcome": "rejected", "remedy": "none", "note": "Dispute timed out after 14 days; no finding on the merits."},
		},
	})
	if err != nil {
		return deal, err
	}
	effect.Inbox = h.dealInbox(dns, id, deal, now)
	for _, item := range effect.Inbox {
		effect.Inbox = append(effect.Inbox, database.ORPInboxItem{OwnerID: item.OwnerID, Message: raw})
	}
	_, err = h.Entry.DB.CommitORP(ctx, database.ORPRecord{
		Party: host, ID: id, Hash: orp.ContentHash(map[string]any{"timeout": deal.ID}), Status: http.StatusOK, Reply: raw,
	}, effect)
	if errors.Is(err, database.ErrORPState) {
		deal, _, err = h.Entry.DB.GetORPDeal(ctx, deal.ID)
	}
	return deal, err
}
