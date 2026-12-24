package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ORPBoardOffer struct {
	ORPOffer
	NegotiableFields []string
}

const boardOfferCols = "id, owner_id::text, party, terms, terms_hash, negotiable_fields, created_at, COALESCE(agent_id::text,'')"
const boardOfferListed = "listed AND (expires_at IS NULL OR expires_at > $1)"

func scanBoardOffer(row pgx.Row) (ORPBoardOffer, error) {
	var o ORPBoardOffer
	err := row.Scan(&o.ID, &o.OwnerID, &o.Party, &o.Terms, &o.TermsHash, &o.NegotiableFields, &o.CreatedAt, &o.AgentID)
	return o, err
}

const ORPBoardOfferPageSize = 50

func (d *DB) ListORPBoardOffers(ctx context.Context, now time.Time, after *ORPBoardOffer) ([]ORPBoardOffer, error) {
	var createdAt *time.Time
	var id string
	if after != nil {
		createdAt, id = &after.CreatedAt, after.ID
	}
	rows, err := d.Pool.Query(ctx, `SELECT `+boardOfferCols+` FROM orp_offers
WHERE `+boardOfferListed+` AND ($2::timestamptz IS NULL OR created_at < $2 OR (created_at = $2 AND id > $3))
ORDER BY created_at DESC, id LIMIT $4`, now, createdAt, id, ORPBoardOfferPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var offers []ORPBoardOffer
	for rows.Next() {
		o, err := scanBoardOffer(rows)
		if err != nil {
			return nil, err
		}
		offers = append(offers, o)
	}
	return offers, rows.Err()
}

func (d *DB) GetORPBoardOffer(ctx context.Context, now time.Time, id string) (ORPBoardOffer, bool, error) {
	o, err := scanBoardOffer(d.Pool.QueryRow(ctx, `SELECT `+boardOfferCols+` FROM orp_offers
WHERE `+boardOfferListed+` AND id=$2`, now, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPBoardOffer{}, false, nil
	}
	return o, err == nil, err
}

func (d *DB) SetORPNegotiableFields(ctx context.Context, offer ORPOffer, fields []string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `UPDATE orp_offers SET negotiable_fields=$4
WHERE id=$1 AND owner_id=$2::uuid AND terms_hash=$3`, offer.ID, offer.OwnerID, offer.TermsHash, fields)
	return tag.RowsAffected() == 1, err
}

func lockBoardSource(ctx context.Context, tx pgx.Tx, offer ORPBoardOffer, now time.Time) error {
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM orp_offers WHERE `+boardOfferListed+`
AND id=$2 AND terms_hash=$3 AND negotiable_fields=$4 FOR SHARE`,
		now, offer.ID, offer.TermsHash, offer.NegotiableFields).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrORPState
	}
	return err
}
