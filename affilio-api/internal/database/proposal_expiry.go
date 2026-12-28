package database

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const proposalDue = `state='proposed' AND parties IS NULL
  AND COALESCE(expires_at, updated_at + interval '7 days') <= `

// ExpiredProposals reads two-party proposals nobody answered by the date they
// gave, or for 7 days when they gave none.
func (d *DB) ExpiredProposals(ctx context.Context, now time.Time, limit int) ([]ORPDeal, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+orpDealSelect+`
FROM orp_deals
WHERE `+proposalDue+`$1
ORDER BY updated_at, id
LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ORPDeal, error) { return scanORPDealRow(row) })
}

// ExpireProposal ends a proposal unless it was answered since it was read.
func (d *DB) ExpireProposal(ctx context.Context, id string, readAt, now time.Time, inbox []ORPInboxItem) (bool, error) {
	var expired bool
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET state='expired', waiting=NULL, updated_at=$3
WHERE id=$1 AND state='proposed' AND updated_at=$2`, id, readAt, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		expired = true
		return insertORPInbox(ctx, tx, inbox)
	})
	return expired && err == nil, err
}
