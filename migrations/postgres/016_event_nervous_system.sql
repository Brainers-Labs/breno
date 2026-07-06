-- Create Event Sourced Store table
CREATE TABLE IF NOT EXISTS event_store (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         UUID NOT NULL,
    aggregate_id   TEXT NOT NULL,
    aggregate_type TEXT NOT NULL,
    event_version  INTEGER NOT NULL,
    event_type     TEXT NOT NULL,
    payload        JSONB NOT NULL DEFAULT '{}',
    metadata       JSONB NOT NULL DEFAULT '{}',
    causation_id   UUID,
    correlation_id UUID,
    trace_id       UUID,
    actor          TEXT,
    source         TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create aggregate snapshots table to prune replays cost
CREATE TABLE IF NOT EXISTS event_snapshots (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            UUID NOT NULL,
    aggregate_id      TEXT NOT NULL,
    aggregate_type    TEXT NOT NULL,
    snapshot_version  INTEGER NOT NULL,
    state             JSONB NOT NULL DEFAULT '{}',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, aggregate_id, aggregate_type, snapshot_version)
);

-- Create Dead Letter Queue table
CREATE TABLE IF NOT EXISTS event_dlq (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         UUID NOT NULL,
    event_id       UUID NOT NULL,
    event_type     TEXT NOT NULL,
    payload        JSONB NOT NULL DEFAULT '{}',
    error_message  TEXT,
    failed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create event triggers mapping event patterns to automated workflows/agents
CREATE TABLE IF NOT EXISTS event_triggers (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id               UUID NOT NULL,
    name                 TEXT NOT NULL,
    event_type_pattern   TEXT NOT NULL,
    agent_id             UUID,
    workflow_template_id UUID,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
