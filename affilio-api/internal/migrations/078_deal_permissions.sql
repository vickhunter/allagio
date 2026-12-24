ALTER TABLE agent_step_modes ADD COLUMN IF NOT EXISTS list TEXT;
UPDATE agent_step_modes SET list = placement_publish WHERE list IS NULL;
ALTER TABLE agent_step_modes
    ALTER COLUMN list SET DEFAULT 'ask',
    ALTER COLUMN list SET NOT NULL,
    ADD COLUMN IF NOT EXISTS propose TEXT NOT NULL DEFAULT 'auto',
    ADD COLUMN IF NOT EXISTS counter TEXT NOT NULL DEFAULT 'auto',
    ADD COLUMN IF NOT EXISTS accept TEXT NOT NULL DEFAULT 'ask';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'agent_step_modes_deal_steps') THEN
        ALTER TABLE agent_step_modes ADD CONSTRAINT agent_step_modes_deal_steps CHECK (
            list IN ('auto', 'ask', 'off') AND propose IN ('auto', 'ask', 'off')
            AND counter IN ('auto', 'ask', 'off') AND accept IN ('auto', 'ask', 'off'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS agent_permissions (
    scope_key TEXT PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    agent_id UUID,
    steps JSONB NOT NULL DEFAULT '{}'::jsonb,
    currency TEXT CHECK (currency ~ '^[A-Z]{3}$'),
    max_per_deal_minor BIGINT CHECK (max_per_deal_minor >= 0),
    max_per_month_minor BIGINT CHECK (max_per_month_minor >= 0),
    ask_above_minor BIGINT CHECK (ask_above_minor >= 0),
    min_price_minor BIGINT CHECK (min_price_minor >= 0),
    paused BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT agent_permissions_scope CHECK (
        (agent_id IS NULL AND scope_key = 'owner:' || owner_id::text AND steps = '{}'::jsonb)
        OR (agent_id IS NOT NULL AND scope_key = 'agent:' || agent_id::text AND NOT paused)
    ),
    CONSTRAINT agent_permissions_currency CHECK (
        currency IS NOT NULL
        OR COALESCE(max_per_deal_minor, max_per_month_minor, ask_above_minor, min_price_minor) IS NULL
    )
);

CREATE INDEX IF NOT EXISTS agent_permissions_owner ON agent_permissions (owner_id);

CREATE TABLE IF NOT EXISTS orp_deal_agents (
    deal_id TEXT NOT NULL REFERENCES orp_deals(id) ON DELETE CASCADE,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL,
    PRIMARY KEY (deal_id, owner_id)
);

CREATE TABLE IF NOT EXISTS orp_deal_spend (
    deal_id TEXT NOT NULL,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    agent_id UUID,
    currency TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    committed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (deal_id, owner_id, currency)
);

CREATE INDEX IF NOT EXISTS orp_deal_spend_month ON orp_deal_spend (owner_id, currency, committed_at);

CREATE TABLE IF NOT EXISTS orp_held_messages (
    id TEXT PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    agent_id UUID,
    party TEXT NOT NULL,
    message_id TEXT NOT NULL,
    step TEXT NOT NULL CHECK (step IN ('propose', 'counter')),
    deal_id TEXT,
    counterparty TEXT NOT NULL DEFAULT '',
    message JSONB NOT NULL,
    terms JSONB NOT NULL,
    terms_hash TEXT NOT NULL,
    base_terms_hash TEXT NOT NULL DEFAULT '',
    decision TEXT CHECK (decision IN ('approved', 'declined', 'change')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS orp_held_messages_open ON orp_held_messages (party, message_id) WHERE decision IS NULL;

CREATE INDEX IF NOT EXISTS orp_held_messages_waiting ON orp_held_messages (owner_id, created_at) WHERE decision IS NULL;

ALTER TABLE orp_offers
    ADD COLUMN IF NOT EXISTS agent_id UUID,
    ADD COLUMN IF NOT EXISTS owner_approved BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS withdrawn_at TIMESTAMPTZ;

UPDATE orp_offers AS offer SET withdrawn_at = message.created_at
FROM orp_messages AS message
WHERE offer.withdrawn_at IS NULL AND NOT offer.listed
  AND message.party = offer.party AND message.status = 200
  AND message.reply #>> '{body,offer}' = offer.id
  AND message.reply #>> '{body,revoked}' = 'true';
