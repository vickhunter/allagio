package database

import "context"

// VerifySeedListingsByHost marks seeded listings for this website host as
// verified. A maker listing their own product on that host is the claim.
// The referral link and the victor-only placement limit come off, because
// the brand has claimed the listing.
func (d *DB) VerifySeedListingsByHost(ctx context.Context, host string) error {
	if host == "" {
		return nil
	}
	_, err := d.Pool.Exec(ctx, `
UPDATE offers o
SET listing_trust = 'verified',
    placement_scope = '',
    referral_link = '',
    updated_at = NOW()
FROM products p
WHERE p.id = o.product_id
  AND o.seed_program_id IS NOT NULL
  AND o.listing_trust <> 'verified'
  AND lower(split_part(split_part(regexp_replace(p.website_url, '^https?://', ''), '/', 1), ':', 1)) = $1`, host)
	return err
}
