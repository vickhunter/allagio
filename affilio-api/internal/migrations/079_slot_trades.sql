CREATE TABLE IF NOT EXISTS slots (
    id TEXT PRIMARY KEY DEFAULT 'sl_' || encode(gen_random_bytes(12), 'hex'),
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    space_id TEXT NOT NULL,
    emptied_at TIMESTAMPTZ,
    loaded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (owner_id, space_id)
);

INSERT INTO slots (owner_id, space_id)
SELECT owner_id, id FROM orp_spaces
WHERE withdrawn_at IS NULL AND space->>'kind' = 'app.slot'
ON CONFLICT (owner_id, space_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS trades (
    deal_id TEXT PRIMARY KEY REFERENCES orp_deals(id) ON DELETE CASCADE,
    slot_id TEXT NOT NULL REFERENCES slots(id) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL,
    freed_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    removed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS trades_one_partner ON trades (slot_id) WHERE freed_at IS NULL;

CREATE TABLE IF NOT EXISTS trade_sides (
    deal_id TEXT NOT NULL REFERENCES trades(deal_id) ON DELETE CASCADE,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    paused_at TIMESTAMPTZ,
    resumed_at TIMESTAMPTZ,
    value_minor BIGINT CHECK (value_minor >= 0),
    currency TEXT CHECK (currency ~ '^[A-Z]{3}$'),
    PRIMARY KEY (deal_id, owner_id),
    CONSTRAINT trade_sides_value CHECK ((value_minor IS NULL) = (currency IS NULL))
);

CREATE INDEX IF NOT EXISTS trade_sides_owner ON trade_sides (owner_id);

CREATE TABLE IF NOT EXISTS trade_placements (
    deal_id TEXT NOT NULL REFERENCES trades(deal_id) ON DELETE CASCADE,
    obligation_id TEXT NOT NULL,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    card TEXT UNIQUE,
    page_host TEXT NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    keep_seconds BIGINT NOT NULL CHECK (keep_seconds > 0),
    ends_at TIMESTAMPTZ,
    seen_at TIMESTAMPTZ,
    opens BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (deal_id, obligation_id)
);
