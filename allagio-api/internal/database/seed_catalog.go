package database

import "context"

// VerifySeedListings marks the seeded listings same reports as this claim.
// same decides the match: a brand host, or a shared portal host plus the
// program slug. The referral link and the victor-only placement limit come
// off, because the brand has claimed the listing.
func (d *DB) VerifySeedListings(ctx context.Context, claimURL string, same func(seedURL string) bool) error {
	if claimURL == "" || same == nil {
		return nil
	}
	rows, err := d.Pool.Query(ctx, `
SELECT o.id, p.website_url
FROM offers o
JOIN products p ON p.id = o.product_id
WHERE o.seed_program_id IS NOT NULL
  AND o.listing_trust <> 'verified'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id, website string
		if err := rows.Scan(&id, &website); err != nil {
			return err
		}
		if same(website) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err = d.Pool.Exec(ctx, `
UPDATE offers
SET listing_trust = 'verified',
    placement_scope = '',
    referral_link = '',
    updated_at = NOW()
WHERE id = ANY($1::uuid[])`, uuidArray(ids))
	return err
}
