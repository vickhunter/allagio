ALTER TABLE launch_counters
    DROP CONSTRAINT IF EXISTS launch_counters_event,
    DROP CONSTRAINT IF EXISTS launch_counters_ref,
    ADD CONSTRAINT launch_counters_event CHECK (event IN ('preview', 'mcp_try', 'signup', 'demo', 'proposal', 'payment')),
    ADD CONSTRAINT launch_counters_ref CHECK (ref IN ('padova', 'amb', 'hn', 'x', 'mcp', 'direct', 'other', 'test', 'linkedin', 'blog', 'reddit'));

ALTER TABLE launch_signups
    DROP CONSTRAINT IF EXISTS launch_signups_ref,
    ADD CONSTRAINT launch_signups_ref CHECK (ref IN ('padova', 'amb', 'hn', 'x', 'mcp', 'direct', 'other', 'test', 'linkedin', 'blog', 'reddit'));
