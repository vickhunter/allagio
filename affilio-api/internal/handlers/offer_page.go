package handlers

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

// offerCursorVersion is the sort the cursor encodes. Version 1 is the D-190
// cursor, which has no category or terms position. A cursor from that sort
// is rejected instead of being read as the start of the new order.
const offerCursorVersion = 2

// offerCursorPayload is the opaque GET /v1/offers cursor. It carries the sort
// position and every query filter that produced the page, so a cursor cannot
// be resumed under a different q, trust, or category.
type offerCursorPayload struct {
	V           int    `json:"v"`
	Trust       string `json:"trust"`
	Q           string `json:"q"`
	Category    string `json:"category"`
	Rank        int    `json:"rank"`
	RowCategory string `json:"row_category"`
	Terms       int    `json:"terms"`
	Date        string `json:"date"`
	ID          string `json:"id"`
}

func offerPage(c *gin.Context, trust, category string) (int, string, *database.PublicOfferCursor, bool) {
	limit, ok := offerPageLimit(c)
	if !ok {
		return 0, "", nil, false
	}
	q := strings.TrimSpace(c.Query("q"))
	after, code := decodeOfferCursor(c.Query("cursor"), trust, q, category)
	if code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": code, "error": offerCursorError(code)})
		return 0, "", nil, false
	}
	return limit, q, after, true
}

func offerPageLimit(c *gin.Context) (int, bool) {
	raw := strings.TrimSpace(c.Query("limit"))
	if raw == "" {
		return 50, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"code": "limit_invalid", "error": "limit must be from 1 to 100"})
		return 0, false
	}
	return n, true
}

func offerCursorError(code string) string {
	if code == "cursor_filter" {
		return "cursor does not match the q, trust, or category filter"
	}
	return "cursor is not valid"
}

func encodeOfferCursor(trust, q, category string, offer database.MarketplaceOffer) string {
	payload := offerCursorPayload{
		V:           offerCursorVersion,
		Trust:       trust,
		Q:           q,
		Category:    category,
		Rank:        trustRank(offer.ListingTrust),
		RowCategory: offer.Category,
		Terms:       termsRank(offer.CommissionText),
		Date:        listingDate(offer.LastChecked),
		ID:          offer.OfferID,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeOfferCursor(raw, trust, q, category string) (*database.PublicOfferCursor, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ""
	}
	encoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, "cursor_invalid"
	}
	var payload offerCursorPayload
	if err := json.Unmarshal(encoded, &payload); err != nil || payload.V != offerCursorVersion || payload.Rank < 0 || payload.Rank > 2 || !validOfferID(payload.ID) {
		return nil, "cursor_invalid"
	}
	if payload.Date != "" {
		if _, err := time.Parse("2006-01-02", payload.Date); err != nil {
			return nil, "cursor_invalid"
		}
	}
	if payload.Trust != trust || payload.Q != q || payload.Category != category {
		return nil, "cursor_filter"
	}
	if payload.Terms != 0 && payload.Terms != 1 {
		return nil, "cursor_invalid"
	}
	return &database.PublicOfferCursor{
		Rank:     payload.Rank,
		Category: payload.RowCategory,
		Terms:    payload.Terms,
		Date:     payload.Date,
		ID:       payload.ID,
	}, ""
}

func validOfferID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}
	}
	return true
}
