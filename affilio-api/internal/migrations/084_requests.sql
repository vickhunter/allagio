CREATE TABLE IF NOT EXISTS requests (
    id TEXT PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    party TEXT NOT NULL,
    body JSONB NOT NULL,
    waiting BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    asked_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS requests_owner ON requests (owner_id) WHERE closed_at IS NULL;
CREATE INDEX IF NOT EXISTS requests_shown ON requests (expires_at) WHERE closed_at IS NULL;

ALTER TABLE orp_deals ADD COLUMN IF NOT EXISTS request_id TEXT REFERENCES requests(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX IF NOT EXISTS orp_deals_open_answer
    ON orp_deals (request_id, offerer_owner)
    WHERE request_id IS NOT NULL AND state IN ('proposed', 'awaiting');
