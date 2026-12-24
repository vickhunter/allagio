package orp

// PartyMoney is what one role pays or earns under the terms, by currency.
// Open is true when an amount has no fixed total: a share, a price per click
// or conversion, or a price the terms do not name.
type PartyMoney struct {
	Totals map[string]int64
	Open   bool
}

func (m PartyMoney) None() bool {
	return !m.Open && len(m.Totals) == 0
}

// Fixed returns the one known total. It is false when the amount is open or
// spread over several currencies.
func (m PartyMoney) Fixed() (Money, bool) {
	if m.Open || len(m.Totals) != 1 {
		return Money{}, false
	}
	for currency, amount := range m.Totals {
		return Money{AmountMinor: amount, Currency: currency}, true
	}
	return Money{}, false
}

// OwedBy reports whether an obligation names this party, by role or by id.
func OwedBy(obligation map[string]any, party, role string) bool {
	by, _ := obligation["by"].(string)
	return by != "" && (by == role || by == party)
}

// MoneyFor sums the pay obligations of one party, and those of everyone else.
func MoneyFor(terms map[string]any, party, role string) (pays, earns PartyMoney) {
	raw, _ := terms["obligations"].([]any)
	placements := int64(0)
	for _, item := range raw {
		if obj, _ := item.(map[string]any); obj["action"] == "place" {
			placements++
		}
	}
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["action"] != "pay" {
			continue
		}
		side := &earns
		if OwedBy(obj, party, role) {
			side = &pays
		}
		amount, currency, known := moneyFields(obj["amount"])
		per, _ := obj["per"].(string)
		if _, share := obj["rate_bps"]; share || !known || (per != "deal" && per != "placement") {
			side.Open = true
			continue
		}
		if after, _ := obj["after"].(string); per == "placement" && after == "" {
			amount *= max(placements, 1)
		}
		if amount == 0 {
			continue
		}
		if side.Totals == nil {
			side.Totals = map[string]int64{}
		}
		side.Totals[currency] += amount
	}
	return pays, earns
}
