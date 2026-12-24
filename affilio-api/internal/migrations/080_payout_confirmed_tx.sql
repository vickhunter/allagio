-- One transaction settles one payout to a payee. The payee's confirm settles
-- it, so only a paid row reserves the transaction, and only for that payee.
DROP INDEX IF EXISTS orp_payouts_chain_tx;
CREATE UNIQUE INDEX IF NOT EXISTS orp_payouts_chain_tx
  ON orp_payouts(payee_owner, chain_tx) WHERE chain_status='verified' AND state='paid';
