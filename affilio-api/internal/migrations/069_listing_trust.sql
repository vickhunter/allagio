-- listing_trust is verified when a maker created the offer, joined when the
-- import file has a referral link, or unverified for public program
-- information. Existing maker-owned offers (no seed_program_id) become
-- verified. Seeded rows become unverified. New maker inserts use the
-- verified default. A file status named verified is research status and does
-- not set this column. Unverified and joined rows must carry last_checked
-- and source_url.

ALTER TABLE offers
    ADD COLUMN IF NOT EXISTS listing_trust TEXT,
    ADD COLUMN IF NOT EXISTS seed_program_id TEXT,
    ADD COLUMN IF NOT EXISTS source_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS commission_text TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS commission_source TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_checked DATE,
    ADD COLUMN IF NOT EXISTS apply_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS referral_link TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS placement_scope TEXT NOT NULL DEFAULT '';

UPDATE offers
SET listing_trust = CASE
    WHEN seed_program_id IS NOT NULL AND seed_program_id <> '' THEN 'unverified'
    ELSE 'verified'
END
WHERE listing_trust IS NULL;

ALTER TABLE offers
    ALTER COLUMN listing_trust SET DEFAULT 'verified';

ALTER TABLE offers
    ALTER COLUMN listing_trust SET NOT NULL;

ALTER TABLE offers DROP CONSTRAINT IF EXISTS offers_listing_trust;
ALTER TABLE offers
    ADD CONSTRAINT offers_listing_trust
    CHECK (listing_trust IN ('verified', 'joined', 'unverified'));

ALTER TABLE offers DROP CONSTRAINT IF EXISTS offers_seed_sources;
ALTER TABLE offers
    ADD CONSTRAINT offers_seed_sources
    CHECK (
        listing_trust = 'verified'
        OR (last_checked IS NOT NULL AND source_url <> '')
    );

CREATE UNIQUE INDEX IF NOT EXISTS offers_seed_program_id
    ON offers (seed_program_id);

CREATE INDEX IF NOT EXISTS offers_listing_trust_checked
    ON offers (listing_trust, last_checked DESC NULLS LAST);
