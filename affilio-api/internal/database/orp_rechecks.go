package database

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const orpDealSelect = `id, offer_id, offerer_owner::text, acceptor_owner::text, offerer_party, acceptor_party,
       terms, terms_hash, state, waiting, obligations, bound, parties, tracking, updated_at, created_at`

func scanORPDealRow(row pgx.Row) (ORPDeal, error) {
	var deal ORPDeal
	var offerID, offererOwner *string
	err := row.Scan(
		&deal.ID, &offerID, &offererOwner, &deal.AcceptorOwner, &deal.OffererParty, &deal.AcceptorParty,
		&deal.Terms, &deal.TermsHash, &deal.State, &deal.Waiting, &deal.Obligations, &deal.Bound, &deal.Parties, &deal.Tracking, &deal.UpdatedAt, &deal.CreatedAt,
	)
	if err != nil {
		return ORPDeal{}, err
	}
	if offerID != nil {
		deal.OfferID = *offerID
	}
	if offererOwner != nil {
		deal.OffererOwner = *offererOwner
	}
	return deal, nil
}

// ListORPChecksDue returns running deals that have an open dispute or a page
// to look at again (P6).
func (d *DB) ListORPChecksDue(ctx context.Context, now time.Time) ([]ORPDeal, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+orpDealSelect+`
FROM orp_deals d
WHERE state IN ('active','disputed')
  AND (EXISTS (SELECT 1 FROM orp_disputes x WHERE x.deal_id=d.id AND x.ended_at IS NULL)
    OR EXISTS (
      SELECT 1 FROM jsonb_array_elements(obligations) o
      WHERE (o->>'next_check')::timestamptz <= $1))
ORDER BY updated_at`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ORPDeal, error) { return scanORPDealRow(row) })
}
