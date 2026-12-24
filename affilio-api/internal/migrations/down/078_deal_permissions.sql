ALTER TABLE orp_offers DROP COLUMN IF EXISTS agent_id, DROP COLUMN IF EXISTS owner_approved, DROP COLUMN IF EXISTS withdrawn_at;
DROP TABLE IF EXISTS orp_held_messages;
DROP TABLE IF EXISTS orp_deal_spend;
DROP TABLE IF EXISTS orp_deal_agents;
DROP TABLE IF EXISTS agent_permissions;
ALTER TABLE agent_step_modes
    DROP CONSTRAINT IF EXISTS agent_step_modes_deal_steps,
    DROP COLUMN IF EXISTS list,
    DROP COLUMN IF EXISTS propose,
    DROP COLUMN IF EXISTS counter,
    DROP COLUMN IF EXISTS accept;
