CREATE TABLE IF NOT EXISTS orp_test_conversions (
    deal_id text NOT NULL REFERENCES orp_deals(id) ON DELETE CASCADE,
    client_id text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    currency text NOT NULL,
    payout_id text NOT NULL UNIQUE REFERENCES orp_payouts(id) DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (deal_id, client_id)
);

ALTER TABLE orp_payouts ADD COLUMN is_test_conversion boolean NOT NULL DEFAULT false;
ALTER TABLE orp_payouts ADD CONSTRAINT orp_test_payout_never_settles CHECK (
    NOT is_test_conversion OR (rail = 'test' AND state = 'held' AND hold_until IS NULL AND sent_at IS NULL
        AND answered_at IS NULL AND ref IS NULL AND chain_tx IS NULL)
);
