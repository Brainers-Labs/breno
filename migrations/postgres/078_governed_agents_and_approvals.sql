-- 078: Governed agents and one approval system (Phase 2, ADR-013).
--
-- The model proposes, policy authorizes, systems execute: an agent is a
-- versioned definition (instructions, tool grants, autonomy ceiling, approval
-- policy per risk) and every consequential step — a connector action or a
-- workflow approval gate — goes through a single approvals table with
-- approver roles, an expiry, the evidence shown and the decision.

CREATE TABLE IF NOT EXISTS agent_definitions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    -- The coded runtime that executes this definition (e.g. SearchAgent, Custom).
    runtime         TEXT NOT NULL,
    owner_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'active',
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_agent_definition_status CHECK (status IN ('active', 'paused', 'archived'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_agent_definitions_org_name
    ON agent_definitions (org_id, lower(name)) WHERE status <> 'archived';

CREATE TABLE IF NOT EXISTS agent_versions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    definition_id    UUID NOT NULL REFERENCES agent_definitions(id) ON DELETE CASCADE,
    org_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    version          INTEGER NOT NULL,
    instructions     TEXT NOT NULL DEFAULT '',
    -- "connector:action" pairs the agent may propose (e.g. slack:slack_post).
    tool_grants      TEXT[] NOT NULL DEFAULT '{}',
    -- Highest risk the agent may ever touch; anything above is denied.
    max_risk         TEXT NOT NULL DEFAULT 'medium',
    -- Per risk: allow | approve | deny. Critical is never "allow" (enforced in code).
    approval_policy  JSONB NOT NULL DEFAULT '{"low":"allow","medium":"approve","high":"approve","critical":"deny"}',
    approver_roles   TEXT[] NOT NULL DEFAULT '{owner,admin}',
    approval_ttl_minutes INTEGER NOT NULL DEFAULT 1440,
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_agent_version UNIQUE (definition_id, version),
    CONSTRAINT chk_agent_version_max_risk CHECK (max_risk IN ('low', 'medium', 'high', 'critical')),
    CONSTRAINT chk_agent_version_ttl CHECK (approval_ttl_minutes BETWEEN 5 AND 10080)
);

CREATE TABLE IF NOT EXISTS approvals (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    subject_type        TEXT NOT NULL,
    subject_id          UUID NOT NULL,
    title               TEXT NOT NULL,
    risk                TEXT NOT NULL,
    requested_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    requested_by_kind   TEXT NOT NULL DEFAULT 'user',
    agent_definition_id UUID REFERENCES agent_definitions(id) ON DELETE SET NULL,
    agent_version       INTEGER,
    reason              TEXT NOT NULL DEFAULT '',
    -- What the approver is shown: the exact payload that will run and why.
    payload             JSONB NOT NULL DEFAULT '{}',
    evidence            JSONB NOT NULL DEFAULT '[]',
    approver_roles      TEXT[] NOT NULL DEFAULT '{owner,admin}',
    requester_may_approve BOOLEAN NOT NULL DEFAULT FALSE,
    -- The deterministic policy decision that created this approval.
    policy_decision     JSONB NOT NULL DEFAULT '{}',
    status              TEXT NOT NULL DEFAULT 'pending',
    expires_at          TIMESTAMPTZ NOT NULL,
    decided_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    decided_at          TIMESTAMPTZ,
    decision_note       TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_approval_subject CHECK (subject_type IN ('action', 'workflow_step')),
    CONSTRAINT chk_approval_risk CHECK (risk IN ('low', 'medium', 'high', 'critical')),
    CONSTRAINT chk_approval_requester_kind CHECK (requested_by_kind IN ('user', 'agent', 'workflow')),
    CONSTRAINT chk_approval_status CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'cancelled')),
    CONSTRAINT chk_approval_decision CHECK (
        (status IN ('approved', 'rejected') AND decided_by IS NOT NULL AND decided_at IS NOT NULL)
        OR status NOT IN ('approved', 'rejected'))
);
-- One open approval per subject.
CREATE UNIQUE INDEX IF NOT EXISTS uq_approvals_open_subject
    ON approvals (subject_type, subject_id) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_approvals_inbox ON approvals (org_id, status, expires_at);

ALTER TABLE actions ADD COLUMN IF NOT EXISTS risk TEXT;
ALTER TABLE actions ADD COLUMN IF NOT EXISTS requested_by_kind TEXT NOT NULL DEFAULT 'user';
ALTER TABLE actions ADD COLUMN IF NOT EXISTS agent_definition_id UUID REFERENCES agent_definitions(id) ON DELETE SET NULL;
ALTER TABLE actions ADD COLUMN IF NOT EXISTS agent_version INTEGER;
ALTER TABLE actions ADD COLUMN IF NOT EXISTS approval_id UUID REFERENCES approvals(id) ON DELETE SET NULL;
ALTER TABLE actions ADD COLUMN IF NOT EXISTS reason TEXT NOT NULL DEFAULT '';

-- An action whose approval lapsed can never run.
ALTER TABLE actions DROP CONSTRAINT IF EXISTS actions_status_check;
ALTER TABLE actions ADD CONSTRAINT actions_status_check
    CHECK (status IN ('pending', 'requires_approval', 'approved', 'executed', 'denied', 'expired'));

ALTER TABLE workflow_steps ADD COLUMN IF NOT EXISTS approval_id UUID REFERENCES approvals(id) ON DELETE SET NULL;

ALTER TABLE agent_tasks ADD COLUMN IF NOT EXISTS agent_definition_id UUID REFERENCES agent_definitions(id) ON DELETE SET NULL;
ALTER TABLE agent_tasks ADD COLUMN IF NOT EXISTS agent_version INTEGER;

-- Tenant isolation (same mechanism as 023/076).
ALTER TABLE agent_definitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_definitions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS agent_definitions_tenant_isolation ON agent_definitions;
CREATE POLICY agent_definitions_tenant_isolation ON agent_definitions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE agent_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_versions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS agent_versions_tenant_isolation ON agent_versions;
CREATE POLICY agent_versions_tenant_isolation ON agent_versions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE approvals FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS approvals_tenant_isolation ON approvals;
CREATE POLICY approvals_tenant_isolation ON approvals
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

-- Actions created before this migration: every one needed its requester's
-- confirmation, which is what the policy now calls a user-confirmed action.
UPDATE actions SET risk = CASE action_name
        WHEN 'email_send' THEN 'high'
        WHEN 'whatsapp_send' THEN 'high'
        ELSE 'medium' END
    WHERE risk IS NULL;
