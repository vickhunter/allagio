UPDATE offers
SET listing_trust = 'verified'
WHERE seed_program_id IS NULL;

ALTER TABLE offers DROP CONSTRAINT IF EXISTS offers_seed_sources;
ALTER TABLE offers
    ADD CONSTRAINT offers_seed_sources
    CHECK (
        listing_trust = 'verified'
        OR (last_checked IS NOT NULL AND source_url <> '')
    );

ALTER TABLE products
    DROP COLUMN verification_token,
    DROP COLUMN verified_at;
