-- 111: durable harness sessions, events and jobs.
--
-- DSH/OpenCode are execution kernels; Breno is the source of truth. A session
-- is created by the control plane, streamed as an append-only event log, and
-- claimed by a worker through a lease. The local harness store is a cache; a
-- restart resumes from the last event sequence, not from process memory.
--
-- Every table carries org_id with a cascading FK so a workspace purge reaches
-- it (see TestEveryOrgTableCascades), and RLS is enabled for defense in depth
-- under the application's own org filters.

CREATE TABLE agent_sessions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id            UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    employee_id       UUID REFERENCES agent_definitions(id) ON DELETE SET NULL,
    employee_version  INTEGER,
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    harness           TEXT NOT NULL,
    harness_version   TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'queued',
    task              TEXT NOT NULL,
    context           JSONB NOT NULL DEFAULT '{}',
    model_provider    TEXT NOT NULL DEFAULT '',
    model             TEXT NOT NULL DEFAULT '',
    budget_coins      INTEGER NOT NULL DEFAULT 0,
    spent_coins       INTEGER NOT NULL DEFAULT 0,
    error             TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at        TIMESTAMPTZ,
    ended_at          TIMESTAMPTZ,
    last_heartbeat_at TIMESTAMPTZ,
    CONSTRAINT chk_agent_session_status CHECK (
        status IN ('queued', 'running', 'waiting_approval', 'completed', 'failed', 'cancelled')
    ),
    CONSTRAINT chk_agent_session_harness CHECK (length(btrim(harness)) > 0),
    CONSTRAINT chk_agent_session_task CHECK (length(btrim(task)) > 0),
    CONSTRAINT chk_agent_session_coins CHECK (budget_coins >= 0 AND spent_coins >= 0),
    CONSTRAINT chk_agent_session_employee_version CHECK (employee_version IS NULL OR employee_version > 0)
);

CREATE INDEX idx_agent_sessions_org_created
    ON agent_sessions (org_id, created_at DESC);
CREATE INDEX idx_agent_sessions_status_heartbeat
    ON agent_sessions (status, last_heartbeat_at)
    WHERE status IN ('running', 'waiting_approval');

CREATE TABLE agent_events (
    id          BIGSERIAL PRIMARY KEY,
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_id  UUID NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
    seq         BIGINT NOT NULL,
    type        TEXT NOT NULL,
    payload     JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_agent_event_seq UNIQUE (session_id, seq),
    CONSTRAINT chk_agent_event_seq CHECK (seq > 0),
    CONSTRAINT chk_agent_event_type CHECK (length(btrim(type)) > 0)
);

CREATE INDEX idx_agent_events_org_created
    ON agent_events (org_id, created_at DESC);

CREATE TABLE agent_jobs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_id       UUID NOT NULL REFERENCES agent_sessions(id) ON DELETE CASCADE,
    status           TEXT NOT NULL DEFAULT 'queued',
    available_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_owner      TEXT NOT NULL DEFAULT '',
    lease_expires_at TIMESTAMPTZ,
    attempts         INTEGER NOT NULL DEFAULT 0,
    last_error       TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_agent_job_status CHECK (
        status IN ('queued', 'leased', 'done', 'failed', 'cancelled')
    ),
    CONSTRAINT chk_agent_job_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_agent_job_lease CHECK (
        (status = 'leased' AND lease_owner <> '' AND lease_expires_at IS NOT NULL)
        OR status <> 'leased'
    )
);

CREATE INDEX idx_agent_jobs_claim
    ON agent_jobs (status, available_at)
    WHERE status = 'queued';
CREATE INDEX idx_agent_jobs_session
    ON agent_jobs (session_id);

ALTER TABLE agent_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_sessions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS agent_sessions_tenant_isolation ON agent_sessions;
CREATE POLICY agent_sessions_tenant_isolation ON agent_sessions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE agent_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS agent_events_tenant_isolation ON agent_events;
CREATE POLICY agent_events_tenant_isolation ON agent_events
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE agent_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_jobs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS agent_jobs_tenant_isolation ON agent_jobs;
CREATE POLICY agent_jobs_tenant_isolation ON agent_jobs
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
