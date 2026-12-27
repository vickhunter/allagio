ALTER TABLE offers ADD COLUMN IF NOT EXISTS pause_grant_id UUID REFERENCES oauth_grants(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS offers_pause_grant ON offers (pause_grant_id) WHERE pause_grant_id IS NOT NULL;
