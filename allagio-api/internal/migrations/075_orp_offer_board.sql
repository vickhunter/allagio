ALTER TABLE orp_offers
    ADD COLUMN IF NOT EXISTS negotiable_fields TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

CREATE FUNCTION pg_temp.orp_offer_expiry(value TEXT) RETURNS TIMESTAMPTZ
LANGUAGE plpgsql AS $$
BEGIN
    RETURN value::timestamptz;
EXCEPTION WHEN data_exception THEN
    RETURN '-infinity'::timestamptz;
END;
$$;

UPDATE orp_offers AS offer
SET expires_at = pg_temp.orp_offer_expiry(message.reply #>> '{body,expires}')
FROM orp_messages AS message
WHERE offer.expires_at IS NULL
  AND message.party = offer.party
  AND message.status = 200
  AND message.reply->>'orp' = '0.3'
  AND message.reply->>'type' = 'offer'
  AND message.reply #>> '{body,id}' = offer.id
  AND message.reply #>> '{body,expires}' IS NOT NULL;

DROP FUNCTION pg_temp.orp_offer_expiry(TEXT);
