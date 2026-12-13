ALTER TABLE orp_payouts ADD COLUMN IF NOT EXISTS mode text NOT NULL DEFAULT 'test'
    CONSTRAINT orp_payouts_mode_check CHECK (mode IN ('test', 'live'));
