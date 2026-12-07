-- Launch metrics. Daily counters and a signup ref. Apply by hand.
-- AUTO_MIGRATE stays off in production. This file is safe to run more than once.
-- These tables store no IP address and no User-Agent.

CREATE TABLE IF NOT EXISTS launch_counters (
    day DATE NOT NULL,
    event TEXT NOT NULL,
    ref TEXT NOT NULL,
    caller_type TEXT NOT NULL,
    count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (day, event, ref, caller_type),
    CONSTRAINT launch_counters_event CHECK (event IN ('preview', 'mcp_try', 'signup')),
    CONSTRAINT launch_counters_ref CHECK (ref IN ('padova', 'amb', 'hn', 'x', 'mcp', 'direct', 'other', 'test')),
    CONSTRAINT launch_counters_caller CHECK (caller_type IN ('browser', 'cli', 'bot', 'team_test')),
    CONSTRAINT launch_counters_count CHECK (count >= 0)
);

CREATE TABLE IF NOT EXISTS launch_signups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ref TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT launch_signups_ref CHECK (ref IN ('padova', 'amb', 'hn', 'x', 'mcp', 'direct', 'other', 'test'))
);

CREATE INDEX IF NOT EXISTS launch_signups_ref ON launch_signups (ref);
