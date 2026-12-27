CREATE TABLE IF NOT EXISTS directory_entries (
    account_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('maker', 'publisher')),
    slug TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    summary TEXT NOT NULL,
    website TEXT NOT NULL,
    groups TEXT[] NOT NULL,
    languages TEXT[] NOT NULL,
    audience TEXT NOT NULL DEFAULT '',
    welcomes TEXT[] NOT NULL DEFAULT '{}',
    refuses TEXT[] NOT NULL DEFAULT '{}',
    listed_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, kind),
    CONSTRAINT directory_entries_listed_slug CHECK (listed_at IS NULL OR slug <> '')
);
CREATE UNIQUE INDEX IF NOT EXISTS directory_entries_slug
    ON directory_entries(kind, slug) WHERE listed_at IS NOT NULL;
