ALTER TABLE products
    ADD COLUMN verification_token TEXT NOT NULL DEFAULT encode(gen_random_bytes(24), 'hex'),
    ADD COLUMN verified_at TIMESTAMPTZ;

ALTER TABLE offers DROP CONSTRAINT IF EXISTS offers_seed_sources;
ALTER TABLE offers
    ADD CONSTRAINT offers_seed_sources
    CHECK (
        listing_trust = 'verified'
        OR seed_program_id IS NULL
        OR (last_checked IS NOT NULL AND source_url <> '')
    );

UPDATE offers
SET listing_trust = 'unverified'
WHERE listing_trust = 'verified'
  AND (seed_program_id IS NULL OR (last_checked IS NOT NULL AND source_url <> ''));
