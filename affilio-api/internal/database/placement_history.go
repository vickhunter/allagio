package database

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"affilio-api/internal/orp"
)

const placementHistoryDays = 90

type PlacementHistory struct {
	VerifiedPlacements90d int       `json:"verified_placements_90d"`
	LastVerifiedAt        time.Time `json:"last_verified_at"`
	WindowDays            int       `json:"window_days"`
}

// PublicPlacementHistory aggregates host-verified ORP obligations for offer or
// party IDs the caller has already selected for public display.
func (d *DB) PublicPlacementHistory(ctx context.Context, offerIDs, partyIDs []string, now time.Time) (map[string]*PlacementHistory, error) {
	histories := make(map[string]*PlacementHistory)
	if len(offerIDs) == 0 && len(partyIDs) == 0 {
		return histories, nil
	}
	cutoff := now.Add(-placementHistoryDays * 24 * time.Hour)
	rows, err := d.Pool.Query(ctx, `
SELECT COALESCE(offer_id,''), offerer_party, acceptor_party, terms, obligations, parties, updated_at
FROM orp_deals
WHERE updated_at >= $3
  AND obligations @> '[{"state":"verified"}]'
  AND (offer_id = ANY($1) OR offerer_party = ANY($2) OR acceptor_party = ANY($2)
       OR EXISTS (
           SELECT 1 FROM unnest($2::text[]) AS p(id)
           WHERE parties->'seats' @> jsonb_build_array(jsonb_build_object('id',p.id))
              OR obligations @> jsonb_build_array(jsonb_build_object('state','verified','verified_by',p.id))
       ))`, offerIDs, partyIDs, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	public := make(map[string]bool, len(offerIDs)+len(partyIDs))
	for _, id := range offerIDs {
		public[id] = true
	}
	for _, id := range partyIDs {
		public[id] = true
	}
	for rows.Next() {
		var deal ORPDeal
		if err := rows.Scan(&deal.OfferID, &deal.OffererParty, &deal.AcceptorParty, &deal.Terms, &deal.Obligations, &deal.Parties, &deal.UpdatedAt); err != nil {
			return nil, err
		}
		for key, proofs := range placementProofs(deal, public, cutoff, now) {
			history := histories[key]
			if history == nil {
				history = &PlacementHistory{WindowDays: placementHistoryDays}
				histories[key] = history
			}
			history.VerifiedPlacements90d += len(proofs)
			for _, at := range proofs {
				if at.After(history.LastVerifiedAt) {
					history.LastVerifiedAt = at.UTC()
				}
			}
		}
	}
	return histories, rows.Err()
}

func placementProofs(deal ORPDeal, public map[string]bool, cutoff, now time.Time) map[string]map[string]time.Time {
	var terms map[string]any
	if json.Unmarshal(deal.Terms, &terms) != nil || terms["test"] == true || orp.TestDeal(terms) {
		return nil
	}
	var obligations []struct {
		ID          string `json:"id"`
		By          string `json:"by"`
		State       string `json:"state"`
		Method      string `json:"method"`
		TestFixture bool   `json:"test_fixture"`
		Slot        bool   `json:"slot"`
		VerifiedAt  string `json:"verified_at"`
		VerifiedBy  string `json:"verified_by"`
	}
	if json.Unmarshal(deal.Obligations, &obligations) != nil {
		return nil
	}
	many, _ := orp.DecodeMany(deal.Parties)
	proofs := make(map[string]map[string]time.Time)
	add := func(key, id string, at time.Time) {
		if !public[key] {
			return
		}
		if proofs[key] == nil {
			proofs[key] = make(map[string]time.Time)
		}
		if at.After(proofs[key][id]) {
			proofs[key][id] = at
		}
	}
	for _, row := range obligations {
		if row.ID == "" || row.State != "verified" || row.Method == "attestation" || row.TestFixture || row.Slot {
			continue
		}
		obligation := orp.ObligationMap(terms, row.ID)
		if obligation["action"] != "place" {
			continue
		}
		at, err := time.Parse(time.RFC3339, row.VerifiedAt)
		if err != nil || at.Before(cutoff) || at.After(now) {
			continue
		}
		add(deal.OfferID, row.ID, at)
		party := row.VerifiedBy
		if party == "" {
			by := row.By
			if by == "" {
				by, _ = obligation["by"].(string)
			}
			party = placementObligor(deal, many, by)
		}
		add(party, row.ID, at)
	}
	return proofs
}

func placementObligor(deal ORPDeal, many orp.Many, by string) string {
	if len(many.Seats) > 0 {
		for _, seat := range many.Seats {
			if seat.ID == by || (!strings.HasPrefix(by, "orp:") && seat.Role == by) {
				return seat.ID
			}
		}
		return ""
	}
	switch by {
	case "offerer", deal.OffererParty:
		return deal.OffererParty
	case "acceptor", deal.AcceptorParty:
		return deal.AcceptorParty
	default:
		return ""
	}
}
