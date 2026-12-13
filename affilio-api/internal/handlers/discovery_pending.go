package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"github.com/gin-gonic/gin"
)

func (h *ORPHost) rejectTestORPListing(c *gin.Context, dns string, msg orp.Message, hash string, terms map[string]any) bool {
	if h.Entry.DB.TestOffers || !database.IsTestOfferTitle(orp.TermsTitle(terms)) {
		return false
	}
	problem := orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: database.ErrTestOfferMode.Error()}
	h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, problem), database.ORPEffect{})
	return true
}

func testOfferReply(raw []byte) bool {
	type offer struct {
		Terms map[string]any `json:"terms"`
	}
	var doc struct {
		Type string `json:"type"`
		Body struct {
			offer
			Items []struct {
				Offer offer `json:"offer"`
			} `json:"items"`
		} `json:"body"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	if doc.Type == "offer" {
		return database.IsTestOfferTitle(orp.TermsTitle(doc.Body.Terms))
	}
	for _, item := range doc.Body.Items {
		if database.IsTestOfferTitle(orp.TermsTitle(item.Offer.Terms)) {
			return true
		}
	}
	return false
}

// pendingOwnerApproval is the label on a waiting offer or space while the
// host is in test mode. The owner has not listed it. Accept stays closed.
const pendingOwnerApproval = "pending owner approval"

// discoveryTestMode is the pending-owner-approval gate. Production sets
// decided from the environment: ALLAGIO_TEST_DISCOVERY=1, or CLAIMS_CHECK
// explicitly stub or off-local, opens it. An unset CLAIMS_CHECK stays closed
// there, including when the resolved mode is the hosted stub default. A test
// host that leaves decided false keeps the previous rule: waiting items show
// unless claims are real.
func discoveryTestMode(claims string, decided, enabled bool) bool {
	if decided {
		return enabled
	}
	return !claimsReal(claims)
}

func (h *ORPHost) discoveryTestMode() bool {
	if h == nil || h.Entry == nil {
		return false
	}
	return discoveryTestMode(h.Entry.ClaimsCheck, h.Entry.PendingDiscoverySet, h.Entry.PendingDiscovery)
}

// markPending adds the owner-approval label. The exact phrase is a fit
// reason. A pitch, when the item has one, keeps the same words and stays
// inside the 280-character suggest limit.
func markPending(item map[string]any) {
	fit, _ := item["fit"].(map[string]any)
	if fit == nil {
		return
	}
	reasons, _ := fit["reasons"].([]any)
	fit["reasons"] = append(reasons, pendingOwnerApproval)
	pitch, _ := item["pitch"].(string)
	if pitch == "" {
		return
	}
	const suffix = " Pending owner approval."
	room := 280 - utf8.RuneCountInString(suffix)
	if room < 1 {
		return
	}
	if utf8.RuneCountInString(pitch) > room {
		pitch = string([]rune(pitch)[:room])
		pitch = strings.TrimRight(pitch, " ")
	}
	item["pitch"] = pitch + suffix
}
