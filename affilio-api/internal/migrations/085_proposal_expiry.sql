ALTER TABLE orp_deals ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS orp_deals_proposed ON orp_deals (updated_at) WHERE state = 'proposed';
