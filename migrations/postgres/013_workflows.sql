-- Migration: 013_workflows.sql
-- Description: Create versioned workflow and execution DAG tables

CREATE TABLE workflow_templates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    name            TEXT NOT NULL,
    description     TEXT,
    trigger_event   TEXT NOT NULL, -- e.g. "document.uploaded"
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, name)
);

CREATE TABLE workflow_versions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workflow_template_id UUID NOT NULL REFERENCES workflow_templates(id) ON DELETE CASCADE,
    version_number       INT NOT NULL,
    definition           JSONB NOT NULL DEFAULT '{}', -- contains steps configurations, retry policies, conditions
    status               TEXT NOT NULL, -- 'Active' | 'Draft' | 'Inactive'
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workflow_template_id, version_number)
);

CREATE TABLE workflow_runs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    workflow_version_id UUID NOT NULL REFERENCES workflow_versions(id) ON DELETE CASCADE,
    status              TEXT NOT NULL, -- 'Running' | 'Succeeded' | 'Failed' | 'Suspended'
    context             JSONB NOT NULL DEFAULT '{}', -- execution variables
    trigger_source      JSONB NOT NULL DEFAULT '{}', -- trigger details (e.g. user, event payload)
    delegation_graph    JSONB NOT NULL DEFAULT '{}', -- parent/child relationship logs
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_workflow_runs_org ON workflow_runs(org_id, status);

CREATE TABLE workflow_steps (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id         UUID NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    node_id        TEXT NOT NULL, -- step key inside the definition
    agent_name     TEXT NOT NULL, -- target executing agent (e.g., 'ComplianceAgent', 'HumanApproval')
    goal           TEXT NOT NULL,
    input_schema   JSONB NOT NULL DEFAULT '{}',
    output_schema  JSONB NOT NULL DEFAULT '{}',
    runtime_input  JSONB NOT NULL DEFAULT '{}',
    runtime_output JSONB NOT NULL DEFAULT '{}',
    status         TEXT NOT NULL, -- 'Pending' | 'Running' | 'Succeeded' | 'Failed' | 'Suspended' | 'Retrying'
    duration_ms    INT NOT NULL DEFAULT 0,
    cost           FLOAT NOT NULL DEFAULT 0.0,
    error_msg      TEXT,
    depends_on     TEXT[] NOT NULL DEFAULT '{}',
    step_order     INT NOT NULL DEFAULT 0,
    retry_count    INT NOT NULL DEFAULT 0,
    max_retries    INT NOT NULL DEFAULT 3,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (run_id, node_id)
);

CREATE INDEX idx_workflow_steps_run ON workflow_steps(run_id);
