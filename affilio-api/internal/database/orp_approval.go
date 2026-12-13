package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ORPListingApproval struct {
	Kind, ID, OwnerID, Party, TermsHash string
	Terms, Waiting                      json.RawMessage
}

func (d *DB) OwnerApprovalName(ctx context.Context, id string) (string, error) {
	var name string
	err := d.Pool.QueryRow(ctx, `
SELECT CASE WHEN position('@' in name) > 0 THEN '' ELSE COALESCE(name, '') END
FROM owners WHERE id=$1::uuid`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

type ORPListingDecision struct {
	Listing    ORPListingApproval
	Escalation string
	Approve    bool
}

func (d *DB) GetORPListingApproval(ctx context.Context, escalation string) (ORPListingApproval, bool, error) {
	var row ORPListingApproval
	err := d.Pool.QueryRow(ctx, `
SELECT 'offer', id, owner_id::text, party, terms, terms_hash, waiting
FROM orp_offers WHERE waiting IS NOT NULL AND waiting->>'escalation'=$1 AND NOT listed
UNION ALL
SELECT 'space', id, owner_id::text, party, space, '', waiting
FROM orp_spaces WHERE waiting IS NOT NULL AND waiting->>'escalation'=$1 AND NOT listed AND withdrawn_at IS NULL
`, escalation).Scan(&row.Kind, &row.ID, &row.OwnerID, &row.Party, &row.Terms, &row.TermsHash, &row.Waiting)
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPListingApproval{}, false, nil
	}
	return row, err == nil, err
}

func applyORPListingDecision(ctx context.Context, tx pgx.Tx, decision ORPListingDecision) error {
	row := decision.Listing
	query := `
UPDATE orp_offers SET listed=$4, waiting=NULL, approval_denied=NOT $4
WHERE id=$1 AND owner_id=$2::uuid AND waiting->>'escalation'=$3 AND NOT listed AND terms_hash=$5`
	if row.Kind == "space" {
		query = `
UPDATE orp_spaces SET listed=$4, waiting=NULL, approval_denied=NOT $4
WHERE id=$1 AND owner_id=$2::uuid AND waiting->>'escalation'=$3 AND NOT listed AND withdrawn_at IS NULL AND $5 = ''`
	}
	tag, err := tx.Exec(ctx, query, row.ID, row.OwnerID, decision.Escalation, decision.Approve, row.TermsHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrORPState
	}
	return nil
}

func nilTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
