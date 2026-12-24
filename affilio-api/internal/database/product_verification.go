package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (d *DB) MarkProductVerified(ctx context.Context, productID, websiteURL string) (bool, error) {
	marked := false
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
UPDATE products SET verified_at=COALESCE(verified_at, NOW())
WHERE id=$1 AND website_url=$2`, productID, websiteURL)
		if err != nil {
			return err
		}
		marked = tag.RowsAffected() > 0
		return refreshOfferTrust(ctx, tx, productID)
	})
	return marked && err == nil, err
}

func refreshOfferTrust(ctx context.Context, tx pgx.Tx, productID string) error {
	_, err := tx.Exec(ctx, `
UPDATE offers o
SET listing_trust = CASE
    WHEN p.verified_at IS NOT NULL
     AND regexp_replace(substring(lower(o.landing_url) FROM '^https://(?:www\.)?([^/?#]+)'), ':443$', '')
       = regexp_replace(substring(lower(p.website_url) FROM '^https://(?:www\.)?([^/?#]+)'), ':443$', '')
    THEN 'verified'
    ELSE 'unverified'
END
FROM products p
WHERE p.id = o.product_id
  AND p.id = $1
  AND o.seed_program_id IS NULL`, productID)
	return err
}

func (d *DB) ProductHasListedOffer(ctx context.Context, productID string) (bool, error) {
	var listed bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM offers WHERE product_id=$1 AND status='listed')`, productID).Scan(&listed)
	return listed, err
}
