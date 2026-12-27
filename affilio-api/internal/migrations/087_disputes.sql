CREATE TABLE IF NOT EXISTS orp_disputes (
    id TEXT PRIMARY KEY DEFAULT 'dsp_' || encode(gen_random_bytes(12), 'hex'),
    deal_id TEXT NOT NULL REFERENCES orp_deals(id) ON DELETE CASCADE,
    obligation TEXT NOT NULL,
    opener TEXT NOT NULL,
    claim TEXT NOT NULL,
    state_before TEXT NOT NULL DEFAULT '',
    notes JSONB NOT NULL DEFAULT '[]'::jsonb,
    opened_at TIMESTAMPTZ NOT NULL,
    answer_by TIMESTAMPTZ,
    answered_at TIMESTAMPTZ,
    reminded_at TIMESTAMPTZ,
    repair_by TIMESTAMPTZ,
    ends_at TIMESTAMPTZ NOT NULL,
    way_out TEXT NOT NULL DEFAULT '',
    agreed_by TEXT[] NOT NULL DEFAULT '{}',
    ended_at TIMESTAMPTZ,
    outcome TEXT CHECK (outcome IN ('settled', 'checked', 'withdrawn', 'not_settled')),
    found BOOLEAN,
    CONSTRAINT orp_disputes_ended CHECK ((ended_at IS NULL) = (outcome IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS orp_disputes_open ON orp_disputes (deal_id, obligation) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS orp_disputes_deal ON orp_disputes (deal_id, opened_at);

CREATE TABLE IF NOT EXISTS orp_check_reviews (
    id TEXT PRIMARY KEY,
    dispute_id TEXT NOT NULL REFERENCES orp_disputes(id) ON DELETE CASCADE,
    asked_by TEXT NOT NULL,
    reason TEXT NOT NULL,
    evidence JSONB NOT NULL DEFAULT '[]'::jsonb,
    asked_at TIMESTAMPTZ NOT NULL,
    answer_by TIMESTAMPTZ NOT NULL,
    answered_at TIMESTAMPTZ,
    corrected BOOLEAN,
    answer TEXT NOT NULL DEFAULT '',
    CONSTRAINT orp_check_reviews_answered CHECK ((answered_at IS NULL) = (corrected IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS orp_check_reviews_open ON orp_check_reviews (dispute_id) WHERE answered_at IS NULL;

-- Deals already in dispute get the same time limits, counted from now. The
-- stored messages are only read.
INSERT INTO orp_disputes (deal_id, obligation, opener, claim, notes, opened_at, answer_by, ends_at)
SELECT DISTINCT ON (d.id, m.body->>'obligation') d.id, m.body->>'obligation', m.sender, COALESCE(m.body->>'claim', 'other'),
       jsonb_build_array(jsonb_build_object('party', m.sender, 'at', to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), 'text', COALESCE(m.body->>'statement', ''))),
       NOW(), CASE WHEN m.sender NOT LIKE '%/host' THEN NOW() + INTERVAL '7 days' END, NOW() + INTERVAL '14 days'
FROM orp_deals d
JOIN LATERAL (
    SELECT i.id, COALESCE(i.message->'body', i.message->'Body') AS body, COALESCE(i.message->>'from', i.message->>'From') AS sender
    FROM orp_inbox i
    WHERE COALESCE(i.message->>'deal', i.message->>'Deal') = d.id
      AND COALESCE(i.message->>'type', i.message->>'Type') = 'dispute'
) m ON m.body->>'action' = 'open' AND m.body->>'obligation' IS NOT NULL AND m.sender IS NOT NULL
WHERE d.state = 'disputed' AND NOT EXISTS (SELECT 1 FROM orp_disputes x WHERE x.deal_id = d.id)
  AND (m.id = (
      SELECT MAX(i.id) FROM orp_inbox i
      WHERE COALESCE(i.message->>'deal', i.message->>'Deal') = d.id
        AND COALESCE(i.message->>'type', i.message->>'Type') = 'dispute'
        AND COALESCE(i.message->'body', i.message->'Body')->>'action' = 'open')
    OR m.sender LIKE '%/host' AND EXISTS (
      SELECT 1 FROM jsonb_array_elements(d.obligations) o
      WHERE o->>'id' = m.body->>'obligation' AND o->>'state' = 'failed'))
ORDER BY d.id, m.body->>'obligation', m.id DESC;

-- A dispute without a readable message still ends in time.
INSERT INTO orp_disputes (deal_id, obligation, opener, claim, opened_at, ends_at)
SELECT d.id, d.obligations->0->>'id', '', 'other', NOW(), NOW() + INTERVAL '14 days'
FROM orp_deals d
WHERE d.state = 'disputed' AND d.obligations->0->>'id' IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM orp_disputes x WHERE x.deal_id = d.id);

UPDATE orp_disputes x SET state_before = COALESCE(o->>'state', '')
FROM orp_deals d, jsonb_array_elements(d.obligations) o
WHERE d.id = x.deal_id AND o->>'id' = x.obligation AND x.ended_at IS NULL AND x.state_before = '';

-- One look was enough to fail a mention before. Those get their time to repair.
UPDATE orp_disputes SET repair_by = NOW() + INTERVAL '7 days'
WHERE ended_at IS NULL AND opener LIKE '%/host' AND claim = 'removed_early' AND state_before = 'failed';

UPDATE orp_payouts p SET state = 'held', hold_until = COALESCE(p.hold_until, NOW())
FROM orp_disputes x
WHERE x.deal_id = p.deal_id AND x.ended_at IS NULL AND x.repair_by IS NOT NULL
  AND p.state = 'reversed' AND COALESCE(p.basis_obligation, '') IN ('', x.obligation);
