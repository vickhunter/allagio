package orp

import "testing"

func TestCatalogTermsPercent(t *testing.T) {
	terms, hash, ok := CatalogTerms(Candidate{
		ID:              "prog",
		Source:          "catalog",
		Name:            "Percent Notes",
		Website:         "https://example.com/notes",
		CommissionUnit:  "percent",
		CommissionValue: 12.5,
		CookieDays:      30,
	})
	if !ok {
		t.Fatal("catalog terms refused")
	}
	if hash != TermsHash(terms) {
		t.Fatalf("hash %s", hash)
	}
	if !Places(terms, "orp:h/a", "acceptor") || Places(terms, "orp:h/b", "offerer") {
		t.Fatalf("roles %+v", terms["obligations"])
	}
	pay := ObligationMap(terms, "commission")
	if pay["window"] != "P30D" || pay["rate_bps"] != 1250 {
		t.Fatalf("pay %+v", pay)
	}
}

func TestTermsRejectEmailAndBadDuration(t *testing.T) {
	terms := map[string]any{
		"title": "Notes for a@b.co",
		"obligations": []any{map[string]any{
			"id": "place", "action": "place", "by": "acceptor", "proof": []any{"proof_url"},
		}},
		"disclosure": map[string]any{"label": "Affiliate link"},
	}
	problem, bad := CheckTerms(terms, "/body/terms")
	if !bad || problem.Code != "invalid_message" {
		t.Fatalf("email %+v bad=%v", problem, bad)
	}
	pay := map[string]any{
		"title": "Pay",
		"obligations": []any{map[string]any{
			"id": "commission", "action": "pay", "by": "offerer", "per": "conversion",
			"rate_bps": 100, "rail": "manual", "window": "P",
		}},
	}
	if _, bad = CheckTerms(pay, "/body/terms"); !bad {
		t.Fatal("P accepted")
	}
	pay["obligations"].([]any)[0].(map[string]any)["window"] = "PT"
	if _, bad = CheckTerms(pay, "/body/terms"); !bad {
		t.Fatal("PT accepted")
	}
	pay["obligations"].([]any)[0].(map[string]any)["window"] = "P30D"
	if _, bad = CheckTerms(pay, "/body/terms"); bad {
		t.Fatal("P30D refused")
	}
}

func TestBuildDirectedPlacementDraftUSD500(t *testing.T) {
	amount := int64(50000)
	terms, hash, liability, problem, bad := BuildDirectedPlacementDraft(DirectedPlacementDraftInput{
		Title:           "Newsletter placement — Acme",
		SpaceKind:       "newsletter.issue",
		Destination:     "https://acme.example/launch",
		Due:             "2026-12-31T23:59:59Z",
		Keep:            "P30D",
		DisclosureLabel: "Sponsored",
		DisclosureLang:  "en",
		AmountMinor:     &amount,
		Currency:        "USD",
	})
	if bad {
		t.Fatalf("draft refused: %+v", problem)
	}
	if hash == "" || hash != TermsHash(terms) {
		t.Fatalf("hash mismatch: got %q want %q", hash, TermsHash(terms))
	}
	if problem, bad := CheckTerms(terms, "/body/terms"); bad {
		t.Fatalf("built terms failed CheckTerms: %+v", problem)
	}
	place := ObligationMap(terms, "placement")
	pay := ObligationMap(terms, "payment")
	if place == nil || pay == nil {
		t.Fatalf("missing obligations: place=%v pay=%v", place, pay)
	}
	if place["by"] != "acceptor" || place["action"] != "place" || place["due"] != "2026-12-31T23:59:59Z" || place["keep"] != "P30D" {
		t.Fatalf("unexpected place obligation: %+v", place)
	}
	if !ProofAllows(place, "link") {
		t.Fatalf("expected link proof on place: %+v", place)
	}
	if pay["by"] != "offerer" || pay["action"] != "pay" || pay["per"] != "deal" || pay["after"] != "placement" {
		t.Fatalf("unexpected pay obligation: %+v", pay)
	}
	if liability.Binding {
		t.Fatal("liability must be non-binding")
	}
	if !liability.Bounded || !liability.StandingAuthorityEligible {
		t.Fatalf("expected bounded liability: %+v", liability)
	}
	if liability.MaxLiability == nil || liability.MaxLiability.AmountMinor != 50000 || liability.MaxLiability.Currency != "USD" {
		t.Fatalf("unexpected max liability: %+v", liability)
	}
}

func TestComputeLiabilityVariableRatesAndCaps(t *testing.T) {
	uncapped := map[string]any{
		"title":      "Affiliate commission",
		"disclosure": map[string]any{"label": "Affiliate link"},
		"obligations": []any{
			map[string]any{"id": "placement", "by": "acceptor", "action": "place", "proof": []any{"link"}},
			map[string]any{"id": "commission", "by": "offerer", "action": "pay", "per": "conversion", "rate_bps": 1500, "after": "placement"},
		},
	}
	summary := ComputeLiability(uncapped)
	if summary.Binding || summary.Bounded || summary.StandingAuthorityEligible {
		t.Fatalf("uncapped variable rate must be unbounded and ineligible: %+v", summary)
	}
	if summary.MaxLiability != nil || len(summary.UnboundedObligations) != 1 || summary.UnboundedObligations[0] != "commission" {
		t.Fatalf("unexpected uncapped summary: %+v", summary)
	}

	capped := map[string]any{
		"title":      "Capped affiliate commission",
		"disclosure": map[string]any{"label": "Affiliate link"},
		"obligations": []any{
			map[string]any{"id": "placement", "by": "acceptor", "action": "place", "proof": []any{"link"}},
			map[string]any{
				"id": "commission", "by": "offerer", "action": "pay", "per": "conversion",
				"rate_bps": 1500, "cap": map[string]any{"amount_minor": 50000, "currency": "USD"}, "after": "placement",
			},
		},
	}
	cappedSummary := ComputeLiability(capped)
	if cappedSummary.Binding || !cappedSummary.Bounded || !cappedSummary.StandingAuthorityEligible {
		t.Fatalf("capped variable rate must be bounded: %+v", cappedSummary)
	}
	if cappedSummary.MaxLiability == nil || cappedSummary.MaxLiability.AmountMinor != 50000 || cappedSummary.MaxLiability.Currency != "USD" {
		t.Fatalf("unexpected capped summary: %+v", cappedSummary)
	}

	// PlanPayouts pays per verified obligation (not multiplied by place.count).
	perPlacementAfter := map[string]any{
		"title":      "Three newsletter mentions in one obligation",
		"disclosure": map[string]any{"label": "Sponsored"},
		"obligations": []any{
			map[string]any{"id": "placement", "by": "acceptor", "action": "place", "count": 3, "proof": []any{"link"}},
			map[string]any{
				"id": "payment", "by": "offerer", "action": "pay", "per": "placement",
				"amount": map[string]any{"amount_minor": 15000, "currency": "USD"}, "after": "placement",
			},
		},
	}
	ppAfterSummary := ComputeLiability(perPlacementAfter)
	if !ppAfterSummary.Bounded || ppAfterSummary.MaxLiability == nil || ppAfterSummary.MaxLiability.AmountMinor != 15000 || ppAfterSummary.MaxLiability.Currency != "USD" {
		t.Fatalf("per-placement with after should pay once per verified obligation (15000): %+v", ppAfterSummary)
	}

	perPlacementMultiOb := map[string]any{
		"title":      "Two separate placement obligations",
		"disclosure": map[string]any{"label": "Sponsored"},
		"obligations": []any{
			map[string]any{"id": "placement-1", "by": "acceptor", "action": "place", "count": 3, "proof": []any{"link"}},
			map[string]any{"id": "placement-2", "by": "acceptor", "action": "place", "count": 2, "proof": []any{"link"}},
			map[string]any{
				"id": "payment", "by": "offerer", "action": "pay", "per": "placement",
				"amount": map[string]any{"amount_minor": 15000, "currency": "USD"},
			},
		},
	}
	ppMultiSummary := ComputeLiability(perPlacementMultiOb)
	if !ppMultiSummary.Bounded || ppMultiSummary.MaxLiability == nil || ppMultiSummary.MaxLiability.AmountMinor != 30000 || ppMultiSummary.MaxLiability.Currency != "USD" {
		t.Fatalf("per-placement without after should pay once per place obligation (30000): %+v", ppMultiSummary)
	}

	// Fixed per-deal payout is not clamped by a lower cap because PlanPayouts pays amount_minor.
	fixedLowerCap := map[string]any{
		"title":      "Fixed deal with lower cap",
		"disclosure": map[string]any{"label": "Sponsored"},
		"obligations": []any{
			map[string]any{"id": "placement", "by": "acceptor", "action": "place", "proof": []any{"link"}},
			map[string]any{
				"id": "payment", "by": "offerer", "action": "pay", "per": "deal",
				"amount": map[string]any{"amount_minor": 50000, "currency": "USD"},
				"cap":    map[string]any{"amount_minor": 10000, "currency": "USD"},
				"after":  "placement",
			},
		},
	}
	fixedLowerCapSummary := ComputeLiability(fixedLowerCap)
	if !fixedLowerCapSummary.Bounded || fixedLowerCapSummary.MaxLiability == nil || fixedLowerCapSummary.MaxLiability.AmountMinor != 50000 || fixedLowerCapSummary.MaxLiability.Currency != "USD" {
		t.Fatalf("fixed deal with lower cap should report full amount_minor 50000: %+v", fixedLowerCapSummary)
	}
}

func TestBuildDirectedPlacementDraftClickAndConversionDoNotTriggerOnPlacementProof(t *testing.T) {
	amount := int64(2000)
	capMinor := int64(50000)
	for _, per := range []string{"conversion", "click"} {
		terms, _, liability, problem, bad := BuildDirectedPlacementDraft(DirectedPlacementDraftInput{
			Title:       "Performance placement — " + per,
			Per:         per,
			AmountMinor: &amount,
			Currency:    "USD",
			CapMinor:    &capMinor,
		})
		if bad {
			t.Fatalf("%s draft refused: %+v", per, problem)
		}
		pay := ObligationMap(terms, "payment")
		if _, hasAfter := pay["after"]; hasAfter {
			t.Fatalf("%s draft must not set after=placement: %+v", per, pay)
		}
		if !liability.Bounded || liability.MaxLiability == nil || liability.MaxLiability.AmountMinor != 50000 {
			t.Fatalf("%s draft liability: %+v", per, liability)
		}
		rawObs, _ := terms["obligations"].([]any)
		obs := make([]map[string]any, 0, len(rawObs))
		for _, item := range rawObs {
			if m, ok := item.(map[string]any); ok {
				obs = append(obs, m)
			}
		}
		planned := PlanPayouts(obs, []ObligationState{{ID: "placement", State: "verified"}}, "offerer-1", "acceptor-1")
		if len(planned) != 0 {
			t.Fatalf("%s draft planned %d payouts on placement proof alone: %+v", per, len(planned), planned)
		}
	}
}
