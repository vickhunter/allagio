DROP INDEX IF EXISTS orp_deals_open_answer;
ALTER TABLE orp_deals DROP COLUMN IF EXISTS request_id;
DROP TABLE IF EXISTS requests;
