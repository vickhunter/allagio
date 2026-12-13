ALTER TABLE owners ADD COLUMN IF NOT EXISTS orp_token_lineage uuid;
ALTER TABLE owners ADD COLUMN IF NOT EXISTS orp_signup_ip_hash text;
ALTER TABLE owners ADD COLUMN IF NOT EXISTS orp_agent_hash text;

-- Refuse shared owner, lineage, or signup address in test mode. A click
-- supplies its own address and declared agent fingerprint as extra signals.
CREATE OR REPLACE FUNCTION orp_same_actor(a uuid, b uuid, click_ip text DEFAULT NULL, click_agent text DEFAULT NULL)
RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT COALESCE(a = b, false) OR EXISTS (
        SELECT 1 FROM owners l
        LEFT JOIN owners r ON r.id = b
        WHERE l.id = a AND (
            COALESCE(l.orp_token_lineage, l.id) = COALESCE(r.orp_token_lineage, r.id)
            OR COALESCE(l.orp_signup_ip_hash, (
                SELECT NULLIF(t.creator_ip_hash, '') FROM agent_join_tokens t
                WHERE t.owner_id = l.id ORDER BY t.created_at LIMIT 1
            )) IN (click_ip, COALESCE(r.orp_signup_ip_hash, (
                SELECT NULLIF(t.creator_ip_hash, '') FROM agent_join_tokens t
                WHERE t.owner_id = r.id ORDER BY t.created_at LIMIT 1
            )))
            OR l.orp_agent_hash = click_agent
        )
    )
$$;
