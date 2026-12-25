-- The older server marks a payout paid when it reads the chain, so it has to
-- read these again. Its index allows one verified payout per transaction, so
-- a second one goes back to pending too.
UPDATE orp_payouts SET chain_status='pending' WHERE state='sent' AND chain_status='verified';
UPDATE orp_payouts p SET chain_status='pending' WHERE p.chain_status='verified' AND EXISTS (
  SELECT 1 FROM orp_payouts o WHERE o.chain_tx=p.chain_tx AND o.chain_status='verified' AND o.id<p.id);
DROP INDEX IF EXISTS orp_payouts_chain_tx;
CREATE UNIQUE INDEX IF NOT EXISTS orp_payouts_chain_tx
  ON orp_payouts(chain_tx) WHERE chain_status='verified';
