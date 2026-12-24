-- The older server marks a payout paid when it reads the chain, so it has to
-- read these again.
UPDATE orp_payouts SET chain_status='pending' WHERE state='sent' AND chain_status='verified';
DROP INDEX IF EXISTS orp_payouts_chain_tx;
CREATE UNIQUE INDEX IF NOT EXISTS orp_payouts_chain_tx
  ON orp_payouts(chain_tx) WHERE chain_status='verified';
