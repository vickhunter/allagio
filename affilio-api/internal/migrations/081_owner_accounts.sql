ALTER TABLE owners ADD COLUMN IF NOT EXISTS account_id UUID REFERENCES owners(id) ON DELETE SET NULL;
ALTER TABLE owners DROP CONSTRAINT IF EXISTS owners_account_other;
ALTER TABLE owners ADD CONSTRAINT owners_account_other CHECK (account_id <> id);
CREATE INDEX IF NOT EXISTS owners_account ON owners ((COALESCE(account_id, id)));
