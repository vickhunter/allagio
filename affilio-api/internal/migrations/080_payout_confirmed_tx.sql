-- One transaction settles one payout. The payee's confirm settles it, so only
-- a paid row reserves the transaction.
DROP INDEX IF EXISTS orp_payouts_chain_tx;
CREATE UNIQUE INDEX IF NOT EXISTS orp_payouts_chain_tx
  ON orp_payouts(chain_tx) WHERE chain_status='verified' AND state='paid';
