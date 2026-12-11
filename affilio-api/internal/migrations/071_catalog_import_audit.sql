-- One row per authenticated catalog import call. Apply by hand.
-- AUTO_MIGRATE stays off in production. This file is safe to run more than once.

CREATE TABLE IF NOT EXISTS catalog_import_audits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    dry_run BOOLEAN NOT NULL,
    created_count INTEGER NOT NULL,
    updated_count INTEGER NOT NULL,
    skipped_count INTEGER NOT NULL,
    rejected_count INTEGER NOT NULL,
    caller_ip TEXT NOT NULL
);
