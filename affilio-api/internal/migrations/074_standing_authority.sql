CREATE TABLE IF NOT EXISTS standing_authority_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL CHECK (version > 0),
    agent_grant_id UUID NOT NULL,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    steps TEXT[] NOT NULL CHECK (steps = ARRAY['activate']),
    allowed_categories TEXT[] NOT NULL CHECK (cardinality(allowed_categories) BETWEEN 1 AND 5),
    currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    max_per_deal_minor BIGINT NOT NULL CHECK (max_per_deal_minor > 0),
    period_cap_minor BIGINT NOT NULL CHECK (period_cap_minor >= max_per_deal_minor),
    period TEXT NOT NULL CHECK (period IN ('day', 'month')),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    UNIQUE (agent_grant_id, version)
);

CREATE UNIQUE INDEX IF NOT EXISTS standing_authority_one_policy
    ON standing_authority_policies (agent_grant_id) WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS standing_authority_owner
    ON standing_authority_policies (owner_id);

CREATE TABLE IF NOT EXISTS standing_authority_reservations (
    deal_id TEXT NOT NULL,
    step TEXT NOT NULL CHECK (step = 'activate'),
    policy_id UUID NOT NULL REFERENCES standing_authority_policies(id) ON DELETE CASCADE,
    terms_hash TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    period_start TIMESTAMP NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (deal_id, step)
);

CREATE INDEX IF NOT EXISTS standing_authority_period
    ON standing_authority_reservations (policy_id, period_start);
