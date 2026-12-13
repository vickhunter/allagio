package handlers

import (
	"strings"
	"unicode/utf8"
)

// pendingOwnerApproval is the label on a waiting offer or space while the
// host is in test mode. The owner has not listed it. Accept stays closed.
const pendingOwnerApproval = "pending owner approval"

// discoveryTestMode is true unless claims check is real. Empty, stub, and
// off-local are the testing host: no money moves, and a waiting offer or
// space can be found. real keeps the list-ask gate.
func discoveryTestMode(claims string) bool {
	return !claimsReal(claims)
}

func (h *ORPHost) discoveryTestMode() bool {
	if h == nil || h.Entry == nil {
		return false
	}
	return discoveryTestMode(h.Entry.ClaimsCheck)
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
