package orp

import (
	"fmt"
	"strings"
)

// hiddenWorkVisits is how many different visitors prove work that the public
// cannot open, unless the deal names another number (PT12).
const hiddenWorkVisits = 10

// VisitsNeeded is how many counted visits prove a place obligation.
func VisitsNeeded(obligation map[string]any) int {
	if n, ok := whole(obligation["clicks"]); ok && n > 0 {
		return n
	}
	if ProofAllows(obligation, "attestation") {
		return hiddenWorkVisits
	}
	return 1
}

// ConfirmWarning tells a party which of its own work only the other side can
// confirm, and what happens when they stay silent (DS15). It is empty when
// there is no such work.
func ConfirmWarning(terms map[string]any, mine func(by string) bool) string {
	raw, _ := terms["obligations"].([]any)
	var warnings []string
	for _, item := range raw {
		obligation, _ := item.(map[string]any)
		by, _ := obligation["by"].(string)
		if obligation["action"] == "pay" || !mine(by) || !ProofAllows(obligation, "attestation") {
			continue
		}
		text := fmt.Sprintf("If the public can't open your work (%v), only the other side can confirm it. If they don't answer within 7 days, it doesn't count as done.", obligation["id"])
		if obligation["action"] == "place" && ProofAllows(obligation, "link") {
			text += fmt.Sprintf(" It does count once the tracked link has %d visits by different people.", VisitsNeeded(obligation))
		}
		warnings = append(warnings, text+" You can open a dispute, and if nobody settles it, you may not be paid.")
	}
	return strings.Join(warnings, " ")
}
