ALTER TABLE orp_offers ADD COLUMN IF NOT EXISTS waiting jsonb;
ALTER TABLE orp_offers ADD COLUMN IF NOT EXISTS approval_denied boolean NOT NULL DEFAULT false;
ALTER TABLE orp_spaces ADD COLUMN IF NOT EXISTS waiting jsonb;
ALTER TABLE orp_spaces ADD COLUMN IF NOT EXISTS approval_denied boolean NOT NULL DEFAULT false;

UPDATE orp_offers AS o
SET waiting = (m.reply->'body'->'waiting') || jsonb_build_object('version', m.reply->>'orp', 'expires', m.reply->'body'->>'expires')
FROM orp_messages AS m
WHERE NOT o.listed AND NOT o.approval_denied AND o.waiting IS NULL AND m.status = 200 AND m.party = o.party
  AND m.reply->>'type' = 'offer'
  AND m.reply->'body'->>'id' = o.id
  AND m.reply->'body'->>'terms_hash' = o.terms_hash
  AND m.reply->'body'->'waiting'->>'escalation' IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM orp_messages AS revoked
    WHERE revoked.party = o.party AND revoked.status = 200
      AND revoked.reply->'body'->>'offer' = o.id
      AND revoked.reply->'body'->>'revoked' = 'true'
  );

UPDATE orp_spaces AS s
SET waiting = (
    SELECT m.reply->'body'->'waiting'
    FROM orp_messages AS m
    WHERE m.party = s.party AND m.status = 200 AND m.reply->>'type' = 'space'
      AND m.reply->'body'->'space' = s.space
      AND m.reply->'body'->'waiting'->>'escalation' IS NOT NULL
    ORDER BY m.created_at DESC, m.message_id DESC LIMIT 1
)
WHERE NOT s.listed AND NOT s.approval_denied AND s.withdrawn_at IS NULL AND s.waiting IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS orp_offers_waiting_escalation ON orp_offers ((waiting->>'escalation')) WHERE waiting IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS orp_spaces_waiting_escalation ON orp_spaces ((waiting->>'escalation')) WHERE waiting IS NOT NULL;
