CREATE TABLE IF NOT EXISTS agent_acts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL,
    step TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('deal', 'offer', 'request', 'space')),
    subject_id TEXT NOT NULL,
    terms_hash TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    undone_at TIMESTAMPTZ,
    replaced_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS agent_acts_recent ON agent_acts (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS agent_acts_subject ON agent_acts (owner_id, kind, subject_id);

CREATE TABLE IF NOT EXISTS hidden_matches (
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    subject_id TEXT NOT NULL,
    match_id TEXT NOT NULL,
    hidden_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (owner_id, subject_id, match_id)
);
