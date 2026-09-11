-- 072: Phase 6 Actions capability layer (vision §6.5, arch §6, ladder 0-3)
-- One connector proof of pattern (Slack slack_post) — not 20 connectors.
-- Gated by Autonomy Ladder 0-3 (4-5 PRE-MVP blocked) and workspace tool boundaries.

CREATE TABLE IF NOT EXISTS actions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    connector_key TEXT NOT NULL,
    action_name   TEXT NOT NULL,
    payload       JSONB NOT NULL DEFAULT '{}'::jsonb,
    status        TEXT NOT NULL CHECK (status IN ('pending','requires_approval','approved','executed','denied')),
    ladder_level  INT NOT NULL CHECK (ladder_level >= 0 AND ladder_level <= 3),
    result        JSONB,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    approved_at   TIMESTAMPTZ,
    executed_at   TIMESTAMPTZ,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_actions_workspace ON actions(workspace_id);
CREATE INDEX IF NOT EXISTS idx_actions_actor ON actions(actor_id);
CREATE INDEX IF NOT EXISTS idx_actions_status ON actions(status);
CREATE INDEX IF NOT EXISTS idx_actions_workspace_status ON actions(workspace_id, status);
CREATE INDEX IF NOT EXISTS idx_actions_connector ON actions(connector_key, action_name);
