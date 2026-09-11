-- 071: Phase 4 Context Bridge (arch §5, §2 AuditEvent, §9)
-- Deliberate, consented, per-request cross-workspace retrieval. Default no bridging.
-- Never a standing merge — each bridge is an audited, opt-in act.

CREATE TABLE IF NOT EXISTS bridge_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_workspace_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    target_workspace_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    actor_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason              TEXT NOT NULL DEFAULT '',
    status              TEXT NOT NULL CHECK (status IN ('pending','consented','denied','expired')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    consented_at        TIMESTAMPTZ,
    expires_at          TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '24 hours',
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (source_workspace_id != target_workspace_id)
);

CREATE INDEX IF NOT EXISTS idx_bridge_requests_source
    ON bridge_requests(source_workspace_id);
CREATE INDEX IF NOT EXISTS idx_bridge_requests_target
    ON bridge_requests(target_workspace_id);
CREATE INDEX IF NOT EXISTS idx_bridge_requests_actor
    ON bridge_requests(actor_id);
CREATE INDEX IF NOT EXISTS idx_bridge_requests_status
    ON bridge_requests(status);
CREATE INDEX IF NOT EXISTS idx_bridge_requests_source_target_actor
    ON bridge_requests(source_workspace_id, target_workspace_id, actor_id);
CREATE INDEX IF NOT EXISTS idx_bridge_requests_expires
    ON bridge_requests(expires_at) WHERE status = 'pending';

-- No UNIQUE(source,target,actor) standing constraint — bridges are per-request,
-- audited, and never a standing merge (arch §5, §9). Multiple pending/consented
-- requests for the same pair over time are allowed; consumers gate on IsConsented.
