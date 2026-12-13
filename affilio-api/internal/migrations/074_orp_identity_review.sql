-- Only the owner and authenticated token ancestry are hard identity signals.
-- Never fall back to rate-limit hashes: those may name an edge or socket peer.
CREATE OR REPLACE FUNCTION orp_actor_overlap(a uuid, b uuid, click_ip text DEFAULT NULL, click_agent text DEFAULT NULL)
RETURNS text LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN a = b OR COALESCE(l.orp_token_lineage, a) = COALESCE(r.orp_token_lineage, b) THEN 'hard'
        WHEN NULLIF(l.orp_signup_ip_hash, '') IN (r.orp_signup_ip_hash, click_ip) THEN 'shared-address'
        WHEN NULLIF(l.orp_agent_hash, '') IN (r.orp_agent_hash, click_agent) THEN 'shared-agent'
    END
    FROM (VALUES (1)) AS singleton(n)
    LEFT JOIN owners l ON l.id = a
    LEFT JOIN owners r ON r.id = b
$$;

CREATE OR REPLACE FUNCTION orp_same_actor(a uuid, b uuid, click_ip text DEFAULT NULL, click_agent text DEFAULT NULL)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT COALESCE(orp_actor_overlap(a, b, click_ip, click_agent) = 'hard', false)
$$;

ALTER TABLE orp_deals ADD COLUMN IF NOT EXISTS identity_review text;

CREATE OR REPLACE FUNCTION orp_label_identity_review()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.offerer_owner IS NOT DISTINCT FROM OLD.offerer_owner
            AND NEW.acceptor_owner IS NOT DISTINCT FROM OLD.acceptor_owner
            AND NEW.parties->'seats' IS NOT DISTINCT FROM OLD.parties->'seats'
            AND NEW.identity_review IS NOT DISTINCT FROM OLD.identity_review THEN
            RETURN NEW;
        END IF;
    END IF;
    WITH participants AS (
        SELECT NEW.offerer_owner AS owner
        UNION SELECT NEW.acceptor_owner
        UNION SELECT NULLIF(seat->>'owner', '')::uuid
              FROM jsonb_array_elements(NEW.parties->'seats') AS seat
    )
    SELECT min(signal) INTO NEW.identity_review
    FROM participants a JOIN participants b ON a.owner < b.owner
    CROSS JOIN LATERAL (SELECT orp_actor_overlap(a.owner, b.owner) AS signal) AS match
    WHERE signal IN ('shared-address', 'shared-agent');
    RETURN NEW;
END
$$;

CREATE OR REPLACE TRIGGER orp_label_identity_review
BEFORE INSERT OR UPDATE OF offerer_owner, acceptor_owner, parties, identity_review ON orp_deals
FOR EACH ROW EXECUTE FUNCTION orp_label_identity_review();

-- Invoke the same labelling rule for rows already present. The special value
-- is replaced by the trigger before the row is written.
UPDATE orp_deals SET identity_review = '' WHERE identity_review IS NULL;

ALTER TABLE orp_payouts ADD COLUMN IF NOT EXISTS identity_review text;
ALTER TABLE orp_payouts ADD COLUMN IF NOT EXISTS identity_reviewed_at timestamptz;

-- Preserve any ordinary hold deadline and transfer evidence on existing rows.
UPDATE orp_payouts p
SET state = 'held', identity_review = orp_actor_overlap(p.payer_owner, p.payee_owner),
    hold_until = COALESCE(p.hold_until, now())
WHERE p.state IN ('held', 'payable', 'sent')
  AND p.identity_reviewed_at IS NULL
  AND orp_actor_overlap(p.payer_owner, p.payee_owner) IN ('shared-address', 'shared-agent');

CREATE OR REPLACE FUNCTION orp_payout_identity_cleared(payer uuid, payee uuid, review text, reviewed_at timestamptz)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT CASE orp_actor_overlap(payer, payee)
        WHEN 'hard' THEN false
        WHEN 'shared-address' THEN reviewed_at IS NOT NULL
        WHEN 'shared-agent' THEN reviewed_at IS NOT NULL
        ELSE review IS NULL OR reviewed_at IS NOT NULL
    END
$$;

-- Operator-only database runbook operation. No agent or owner route calls it.
CREATE OR REPLACE FUNCTION orp_release_identity_hold(payout_id text)
RETURNS boolean LANGUAGE sql AS $$
    WITH reviewed AS (
        UPDATE orp_payouts
        SET identity_reviewed_at = now()
        WHERE id = payout_id AND state = 'held' AND identity_review IS NOT NULL
          AND identity_reviewed_at IS NULL AND NOT orp_same_actor(payer_owner, payee_owner)
        RETURNING id
    )
    SELECT EXISTS (SELECT 1 FROM reviewed)
$$;
