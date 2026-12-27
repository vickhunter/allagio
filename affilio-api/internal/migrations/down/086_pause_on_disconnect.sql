DROP INDEX IF EXISTS offers_pause_grant;
ALTER TABLE offers DROP COLUMN IF EXISTS pause_grant_id;
