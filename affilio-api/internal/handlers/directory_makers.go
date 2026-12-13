package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// DirectoryMakers is GET /v1/directory/makers. It lists the parties whose
// standing offers are listed — data an ORP discover already returns — so a
// caller can browse the marketplace without speaking the envelope. The
// makers account table holds emails and keys and is never read here.
// A failed database read is 503. That is not an empty list.
func (h *HostedHandler) DirectoryMakers(c *gin.Context) {
	if err := directoryMakersReady(c.Request.Context(), h.DB); err != nil {
		log.Printf("directory makers unavailable: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
		return
	}
	offers, err := h.DB.ListORPOffers(c.Request.Context(), 200)
	if err != nil {
		log.Printf("directory makers list: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
		return
	}
	now := time.Now()
	type row struct {
		count  int
		titles []any
		tests  []gin.H
	}
	byParty := map[string]*row{}
	order := []string{}
	for _, offer := range offers {
		terms, err := decodeObject(offer.Terms)
		if err != nil || orp.OfferExpired(terms, now) {
			continue
		}
		entry, seen := byParty[offer.Party]
		if !seen {
			entry = &row{titles: []any{}}
			byParty[offer.Party] = entry
			order = append(order, offer.Party)
		}
		entry.count++
		if len(entry.titles) < 5 {
			if title := orp.TermsTitle(terms); title != "" {
				entry.titles = append(entry.titles, title)
				if database.IsTestOfferTitle(title) {
					entry.tests = append(entry.tests, gin.H{"title": title, "test": true, "badge": "TEST"})
				}
			}
		}
	}
	items := make([]any, 0, len(order))
	for _, party := range order {
		entry := byParty[party]
		item := map[string]any{
			"party":       party,
			"offer_count": entry.count,
			"titles":      entry.titles,
		}
		if len(entry.tests) > 0 {
			item["test_offers"] = entry.tests
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{
		"items":       items,
		"next_cursor": nil,
		"total":       len(items),
	})
}

// DirectoryPublishers is GET /v1/directory/publishers. It lists publisher
// spaces with the locator removed. Waiting spaces are included, labelled
// pending owner approval, only when pending discovery is opted in. Otherwise
// the list stays empty. The sites table is not read: it holds keys and emails.
func (h *HostedHandler) DirectoryPublishers(c *gin.Context) {
	if err := directoryMakersReady(c.Request.Context(), h.DB); err != nil {
		log.Printf("directory publishers unavailable: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
		return
	}
	if h == nil || !h.pendingDiscoveryOpen() {
		c.JSON(http.StatusOK, gin.H{
			"items":       []any{},
			"next_cursor": nil,
			"total":       0,
		})
		return
	}
	spaces, err := h.DB.ListORPSpacesForDiscovery(c.Request.Context(), 200, true)
	if err != nil {
		log.Printf("directory publishers list: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
		return
	}
	items := make([]any, 0, len(spaces))
	for _, stored := range spaces {
		var space map[string]any
		if json.Unmarshal(stored.Space, &space) != nil {
			continue
		}
		delete(space, "locator")
		entry := map[string]any{
			"party":      stored.Party,
			"title":      space["title"],
			"categories": spaceTopics(space),
		}
		if !stored.Listed {
			entry["approval"] = pendingOwnerApproval
		}
		items = append(items, entry)
	}
	c.JSON(http.StatusOK, gin.H{
		"items":       items,
		"next_cursor": nil,
		"total":       len(items),
	})
}

func (h *HostedHandler) pendingDiscoveryOpen() bool {
	if h == nil {
		return false
	}
	return discoveryTestMode(h.ClaimsCheck, h.PendingDiscoverySet, h.PendingDiscovery)
}

func spaceTopics(space map[string]any) []any {
	topics, _ := space["topics"].([]any)
	if topics == nil {
		return []any{}
	}
	return topics
}

func directoryMakersReady(ctx context.Context, db *database.DB) error {
	if db == nil || db.Pool == nil {
		return errors.New("directory unavailable")
	}
	var one int
	if err := db.Pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		return err
	}
	if one != 1 {
		return errors.New("directory unavailable")
	}
	return nil
}
