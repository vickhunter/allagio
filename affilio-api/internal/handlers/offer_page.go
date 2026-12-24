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
// be resumed under different filters.
type offerCursorPayload struct {
	V           int    `json:"v"`
	Trust       string `json:"trust"`
	Q           string `json:"q"`
	Category    string `json:"category"`
	Audience    string `json:"audience,omitempty"`
	PriceMax    *int64 `json:"price_max_minor,omitempty"`
	Currency    string `json:"currency,omitempty"`
	Rank        int    `json:"rank"`
	RowCategory string `json:"row_category"`
	Terms       int    `json:"terms"`
	Date        string `json:"date"`
	ID          string `json:"id"`
}

func offerPage(c *gin.Context, filters database.PublicOfferFilters) (int, *database.PublicOfferCursor, bool) {
	limit, ok := offerPageLimit(c)
	if !ok {
		return 0, nil, false
	}
	after, code := decodeOfferCursor(c.Query("cursor"), filters)
	if code != "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": code, "error": offerCursorError(code)})
		return 0, nil, false
	}
	return limit, after, true
}

func publicOfferBuyerFilters(c *gin.Context, filters *database.PublicOfferFilters) bool {
	filters.Audience = strings.ToLower(strings.TrimSpace(c.Query("audience")))
	price, hasPrice := c.GetQuery("price_max_minor")
	currency, hasCurrency := c.GetQuery("currency")
	if hasPrice {
		max, err := strconv.ParseInt(strings.TrimSpace(price), 10, 64)
		if err != nil || max < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"code": "price_max_invalid", "error": "price_max_minor must be a non-negative integer"})
			return false
		}
		filters.PriceMaxMinor = &max
	}
	if hasCurrency {
		normalized, valid := normalizePricingCurrency(currency)
		if !valid {
			c.JSON(http.StatusBadRequest, gin.H{"code": "currency_invalid", "error": "currency must be a three-letter code"})
			return false
		}
		filters.Currency = normalized
	}
	if hasPrice != hasCurrency {
		c.JSON(http.StatusBadRequest, gin.H{"code": "pricing_filter_invalid", "error": "price_max_minor and currency must be provided together"})
		return false
	}
	return true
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
		return "cursor does not match the offer filters"
	}
	return "cursor is not valid"
}

func encodeOfferCursor(filters database.PublicOfferFilters, offer database.MarketplaceOffer) string {
	payload := offerCursorPayload{
		V:           offerCursorVersion,
		Trust:       filters.Trust,
		Q:           filters.Query,
		Category:    filters.Category,
		Audience:    filters.Audience,
		PriceMax:    filters.PriceMaxMinor,
		Currency:    filters.Currency,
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

func decodeOfferCursor(raw string, filters database.PublicOfferFilters) (*database.PublicOfferCursor, string) {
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
	if payload.Trust != filters.Trust || payload.Q != filters.Query || payload.Category != filters.Category ||
		payload.Audience != filters.Audience || payload.Currency != filters.Currency || !samePriceMax(payload.PriceMax, filters.PriceMaxMinor) {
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

func samePriceMax(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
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
