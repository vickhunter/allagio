package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrORPConversionConflict = errors.New("test conversion conflicts with the deal or a prior conversion")

type ORPConversionBasis struct {
	ClientID    string `json:"client_id"`
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

func (d *DB) RecordORPTestConversion(ctx context.Context, basis ORPConversionBasis, p ORPPayout, inbox []ORPInboxItem, now time.Time) (ORPPayout, bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return ORPPayout{}, false, err
	}
	defer tx.Rollback(ctx)
	var state string
	if err = tx.QueryRow(ctx, `SELECT state FROM orp_deals WHERE id=$1 FOR UPDATE`, p.DealID).Scan(&state); err != nil {
		return ORPPayout{}, false, err
	}
	var existingID, currency string
	var minor int64
	err = tx.QueryRow(ctx, `SELECT payout_id, amount_minor, currency FROM orp_test_conversions
WHERE deal_id=$1 AND client_id=$2`, p.DealID, basis.ClientID).Scan(&existingID, &minor, &currency)
	if err == nil {
		if minor != basis.AmountMinor || currency != basis.Currency {
			return ORPPayout{}, false, ErrORPConversionConflict
		}
		stored, err := scanORPPayout(tx.QueryRow(ctx, `SELECT `+orpPayoutCols+` FROM orp_payouts WHERE id=$1`, existingID))
		return stored, false, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ORPPayout{}, false, err
	}
	if state != "active" {
		return ORPPayout{}, false, ErrORPConversionConflict
	}
	stored, err := scanORPPayout(tx.QueryRow(ctx, `
INSERT INTO orp_payouts(id, deal_id, obligation, basis_obligation, payer_owner, payer_party,
    payee_owner, payee_party, state, amount_minor, currency, rail, basis, created_at, is_test_conversion, mode)
SELECT $1,$2,$3,$1,$4::uuid,$5,$6::uuid,$7,'held',$8,$9,'test','attestation',$10,true,'test'
WHERE orp_actor_overlap($4::uuid,$6::uuid) IS DISTINCT FROM 'hard'
RETURNING `+orpPayoutCols, p.ID, p.DealID, p.Obligation, p.PayerOwner, p.PayerParty, p.PayeeOwner,
		p.PayeeParty, p.AmountMinor, p.Currency, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPPayout{}, false, ErrORPConversionConflict
	}
	if err != nil {
		return ORPPayout{}, false, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO orp_test_conversions(deal_id,client_id,amount_minor,currency,payout_id)
VALUES($1,$2,$3,$4,$5)`, p.DealID, basis.ClientID, basis.AmountMinor, basis.Currency, p.ID); err != nil {
		return ORPPayout{}, false, err
	}
	for _, item := range inbox {
		if _, err = tx.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message) VALUES($1::uuid,$2)`, item.OwnerID, item.Message); err != nil {
			return ORPPayout{}, false, err
		}
	}
	return stored, true, tx.Commit(ctx)
}

type ORPOutcomeTotals struct {
	Currency      string `json:"currency"`
	EarnedMinor   int64  `json:"earned_minor"`
	PaidTestMinor int64  `json:"paid_test_minor"`
}

func (d *DB) ORPOutcomeSummary(ctx context.Context, dealID string) (int64, []ORPOutcomeTotals, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT currency, SUM(amount_minor), COALESCE(SUM(amount_minor) FILTER (WHERE is_test_conversion),0),
    COUNT(*) FILTER (WHERE is_test_conversion)
FROM orp_payouts
WHERE deal_id=$1 AND state NOT IN ('reversed','failed') AND (is_test_conversion OR
    orp_payout_identity_cleared(payer_owner, payee_owner, identity_review, identity_reviewed_at))
GROUP BY currency ORDER BY currency`, dealID)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var conversions int64
	totals := []ORPOutcomeTotals{}
	for rows.Next() {
		var n int64
		var total ORPOutcomeTotals
		if err := rows.Scan(&total.Currency, &total.EarnedMinor, &total.PaidTestMinor, &n); err != nil {
			return 0, nil, err
		}
		conversions += n
		totals = append(totals, total)
	}
	return conversions, totals, rows.Err()
}
