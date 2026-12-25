DROP INDEX IF EXISTS owners_account;
ALTER TABLE owners DROP CONSTRAINT IF EXISTS owners_account_other;
ALTER TABLE owners DROP COLUMN IF EXISTS account_id;
