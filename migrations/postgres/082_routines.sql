-- 082: routines (ADR-018). A routine runs a governed agent on a schedule
-- with fixed instructions, as the person who owns it and under the agent's
-- own policy. Every scheduled slot is claimed exactly once (unique run per
-- routine and slot), so replicas and restarts never double-fire.

CREATE TABLE IF NOT EXISTS routines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    owner_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    agent_definition_id UUID NOT NULL REFERENCES agent_definitions(id) ON DELETE CASCADE,
    instructions        TEXT NOT NULL,
    -- weekly: days (0 = Sunday) and times ("HH:MM") in timezone; cron: a
    -- five-field expression in timezone.
    schedule_kind       TEXT NOT NULL,
    days                SMALLINT[] NOT NULL DEFAULT '{}',
    times               TEXT[] NOT NULL DEFAULT '{}',
    cron                TEXT NOT NULL DEFAULT '',
    timezone            TEXT NOT NULL DEFAULT 'UTC',
    -- notify: the owner gets each result in their notifications. history:
    -- results stay in the run history. Failures always notify.
    destination         TEXT NOT NULL DEFAULT 'notify',
    status              TEXT NOT NULL DEFAULT 'active',
    pause_reason        TEXT NOT NULL DEFAULT '',
    next_run_at         TIMESTAMPTZ,
    last_run_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_routine_kind CHECK (schedule_kind IN ('weekly', 'cron')),
    CONSTRAINT chk_routine_destination CHECK (destination IN ('notify', 'history')),
    CONSTRAINT chk_routine_status CHECK (status IN ('active', 'paused')),
    CONSTRAINT chk_routine_next CHECK (status <> 'active' OR next_run_at IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_routines_due ON routines (org_id, next_run_at) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS routine_runs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    routine_id      UUID NOT NULL REFERENCES routines(id) ON DELETE CASCADE,
    trigger         TEXT NOT NULL,
    scheduled_for   TIMESTAMPTZ NOT NULL,
    status          TEXT NOT NULL DEFAULT 'queued',
    task_id         UUID,
    summary         TEXT NOT NULL DEFAULT '',
    action_outcomes JSONB NOT NULL DEFAULT '[]'::jsonb,
    error           TEXT NOT NULL DEFAULT '',
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_routine_run_trigger CHECK (trigger IN ('schedule', 'manual')),
    CONSTRAINT chk_routine_run_status CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'skipped'))
);

-- Exactly one run per scheduled slot.
CREATE UNIQUE INDEX IF NOT EXISTS uq_routine_run_slot ON routine_runs (routine_id, scheduled_for) WHERE trigger = 'schedule';
CREATE INDEX IF NOT EXISTS idx_routine_runs_routine ON routine_runs (routine_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_routine_runs_open ON routine_runs (org_id, status) WHERE status IN ('queued', 'running');

-- Tenant isolation (same mechanism as 023/076/078/081).
ALTER TABLE routines ENABLE ROW LEVEL SECURITY;
ALTER TABLE routines FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS routines_tenant_isolation ON routines;
CREATE POLICY routines_tenant_isolation ON routines
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE routine_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE routine_runs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS routine_runs_tenant_isolation ON routine_runs;
CREATE POLICY routine_runs_tenant_isolation ON routine_runs
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
