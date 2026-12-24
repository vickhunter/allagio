package orp

import "testing"

func TestMoneyForNamesThePartyByRoleOrID(t *testing.T) {
	pay := func(by string) map[string]any {
		return map[string]any{"action": "pay", "by": by, "per": "deal", "amount": map[string]any{"amount_minor": float64(500), "currency": "USD"}}
	}
	for _, by := range []string{"acceptor", "orp:h/a"} {
		terms := map[string]any{"obligations": []any{pay(by)}}
		pays, earns := MoneyFor(terms, "orp:h/a", "acceptor")
		if total, ok := pays.Fixed(); !ok || total.AmountMinor != 500 || !earns.None() {
			t.Fatalf("%s pays %v, earns %v", by, pays, earns)
		}
		pays, earns = MoneyFor(terms, "orp:h/b", "offerer")
		if total, ok := earns.Fixed(); !ok || total.AmountMinor != 500 || !pays.None() {
			t.Fatalf("the other party of %s pays %v, earns %v", by, pays, earns)
		}
	}
}
