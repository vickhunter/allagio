CREATE TABLE IF NOT EXISTS deal_pages (
    deal_id TEXT PRIMARY KEY REFERENCES orp_deals(id) ON DELETE CASCADE,
    slug TEXT UNIQUE,
    page JSONB,
    confirmed_hash TEXT NOT NULL DEFAULT '',
    confirmed_at TIMESTAMPTZ,
    refusal TEXT NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ,
    taken_down_at TIMESTAMPTZ,
    taken_down_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS deal_pages_published ON deal_pages (published_at DESC) WHERE published_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS deal_page_sides (
    deal_id TEXT NOT NULL REFERENCES deal_pages(deal_id) ON DELETE CASCADE,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    website TEXT NOT NULL,
    comment TEXT NOT NULL DEFAULT '',
    hide_price BOOLEAN NOT NULL DEFAULT FALSE,
    yes_hash TEXT NOT NULL DEFAULT '',
    yes_at TIMESTAMPTZ,
    PRIMARY KEY (deal_id, owner_id)
);
