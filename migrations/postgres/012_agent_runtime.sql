-- Migration: 012_agent_runtime.sql
-- Description: Create tables for Agent Runtime & Orchestration Framework

CREATE TABLE agent_tasks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    agent_name      TEXT NOT NULL, -- e.g. "ExecutiveAgent", "DocumentAgent"
    goal            TEXT NOT NULL,
    inputs          JSONB DEFAULT '{}',
    outputs         JSONB DEFAULT '{}',
    error_msg       TEXT,
    status          TEXT NOT NULL, -- 'Pending' | 'Running' | 'Succeeded' | 'Failed'
    duration_ms     INT NOT NULL DEFAULT 0,
    cost            FLOAT NOT NULL DEFAULT 0.0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_agent_tasks_org ON agent_tasks(org_id, status);
CREATE INDEX idx_agent_tasks_lookup ON agent_tasks(agent_name, status);

CREATE TABLE agent_messages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    task_id         UUID NOT NULL REFERENCES agent_tasks(id) ON DELETE CASCADE,
    sender          TEXT NOT NULL, -- e.g. "ExecutiveAgent"
    recipient       TEXT NOT NULL, -- e.g. "ComplianceAgent"
    payload         JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_agent_messages_task ON agent_messages(task_id);
