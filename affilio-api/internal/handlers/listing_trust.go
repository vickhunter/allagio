package handlers

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
	"github.com/gin-gonic/gin"
)

func categoryFilter(c *gin.Context) (string, bool) {
	slug := strings.TrimSpace(c.Query("category"))
	if slug == "" || catalogtax.Known(slug) {
		return slug, true
	}
	c.JSON(http.StatusBadRequest, gin.H{
		"code":  "category_unknown",
		"error": "category must be a taxonomy slug",
	})
	return "", false
}

func listingTrustFilter(c *gin.Context) (string, bool) {
	trust := strings.TrimSpace(c.Query("trust"))
	switch trust {
	case "", databaseTrustVerified, databaseTrustJoined, databaseTrustUnverified:
		return trust, true
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  "trust_unknown",
			"error": "trust must be verified, joined, or unverified",
		})
		return "", false
	}
}

const (
	databaseTrustVerified   = "verified"
	databaseTrustJoined     = "joined"
	databaseTrustUnverified = "unverified"
)

func listingFields(offer database.MarketplaceOffer) gin.H {
	card := listingCard(offer.ListingTrust, offer.SourceURL, offer.CommissionText, offer.CommissionSource, offer.ApplyURL, offer.LastChecked)
	card["apply_url"] = publicApplyURL(offer.ApplyURL)
	if database.IsTestOfferTitle(offer.ProductName) {
		card["test"], card["badge"] = true, "TEST"
	}
	if offer.Category == "" {
		card["category"] = nil
	} else {
		card["category"] = offer.Category
	}
	return card
}

func listingCard(trust, sourceURL, commissionText, commissionSource, applyURL string, checked *time.Time) gin.H {
	return gin.H{
		"listing_trust":     trust,
		"last_checked":      listingDate(checked),
		"source_url":        sourceURL,
		"commission_text":   commissionText,
		"commission_source": commissionSource,
		"apply_url":         applyURL,
	}
}

func listingDate(checked *time.Time) string {
	if checked == nil || checked.IsZero() {
		return ""
	}
	return checked.UTC().Format("2006-01-02")
}

// sortByListingTrust orders verified, then joined, then unverified, then
// category, then a quoted commission before "terms on application", then
// last_checked descending. Relevance is the tie-break inside that order.
func sortByListingTrust(offers []database.MarketplaceOffer, order []int, scores []int) []int {
	idxs := append([]int(nil), order...)
	sort.SliceStable(idxs, func(i, j int) bool {
		a := offers[idxs[i]]
		b := offers[idxs[j]]
		if ra, rb := trustRank(a.ListingTrust), trustRank(b.ListingTrust); ra != rb {
			return ra < rb
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if ta, tb := termsRank(a.CommissionText), termsRank(b.CommissionText); ta != tb {
			return ta < tb
		}
		aHas, aAt := checkedAt(a.LastChecked)
		bHas, bAt := checkedAt(b.LastChecked)
		if aHas != bHas {
			return aHas
		}
		if aHas && !aAt.Equal(bAt) {
			return aAt.After(bAt)
		}
		return scores[idxs[i]] > scores[idxs[j]]
	})
	return idxs
}

// termsRank is 1 when the stored commission text is exactly "terms on
// application". Quoted terms, and an empty withheld quote, stay at 0 so
// they sort first inside the same trust tier and category.
func termsRank(text string) int {
	if strings.EqualFold(strings.TrimSpace(text), "terms on application") {
		return 1
	}
	return 0
}

func trustRank(trust string) int {
	switch trust {
	case databaseTrustVerified:
		return 0
	case databaseTrustJoined:
		return 1
	default:
		return 2
	}
}

func checkedAt(t *time.Time) (bool, time.Time) {
	if t == nil || t.IsZero() {
		return false, time.Time{}
	}
	return true, t.UTC()
}
