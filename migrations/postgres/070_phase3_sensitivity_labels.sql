-- 070: Phase 3 sensitivity-label governance (vision §6.3, arch §3)
-- Fifth governance layer: tenant/spaces/shares/RBAC exist, sensitivity labels missing.
-- Extends RBAC, does not replace it. Workspace-scoped catalog + role/user grants.

-- Label catalog per workspace (workspace_id FK -> organizations, alias per arch §7.3)
CREATE TABLE IF NOT EXISTS knowledge_labels (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name          VARCHAR(100) NOT NULL,
    sensitivity   VARCHAR(50) NOT NULL CHECK (sensitivity IN ('public','internal','confidential','restricted')),
    description   TEXT NOT NULL DEFAULT '',
    created_by    UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, sensitivity),
    UNIQUE (workspace_id, name)
);

CREATE INDEX IF NOT EXISTS idx_knowledge_labels_workspace
    ON knowledge_labels(workspace_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_labels_workspace_sensitivity
    ON knowledge_labels(workspace_id, sensitivity);

-- Grants: which role or user may read a given sensitivity label (extend RBAC, not fork)
CREATE TABLE IF NOT EXISTS label_grants (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    label_id      UUID NOT NULL REFERENCES knowledge_labels(id) ON DELETE CASCADE,
    role_id       UUID REFERENCES roles(id) ON DELETE CASCADE,
    user_id       UUID REFERENCES users(id) ON DELETE CASCADE,
    granted_by    UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (
        (role_id IS NOT NULL AND user_id IS NULL) OR
        (role_id IS NULL AND user_id IS NOT NULL)
    )
);

-- Prevent duplicate grants (null-aware: partial unique indexes)
CREATE UNIQUE INDEX IF NOT EXISTS uniq_label_grant_role
    ON label_grants(label_id, role_id) WHERE role_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uniq_label_grant_user
    ON label_grants(label_id, user_id) WHERE user_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_label_grants_workspace
    ON label_grants(workspace_id);
CREATE INDEX IF NOT EXISTS idx_label_grants_label
    ON label_grants(label_id);
CREATE INDEX IF NOT EXISTS idx_label_grants_role
    ON label_grants(role_id) WHERE role_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_label_grants_user
    ON label_grants(user_id) WHERE user_id IS NOT NULL;

-- Attach sensitivity to Postgres resources (Phase 1 envelope already covers memory_records)
ALTER TABLE documents ADD COLUMN IF NOT EXISTS sensitivity TEXT NOT NULL DEFAULT 'internal'
    CHECK (sensitivity IN ('public','internal','confidential','restricted'));
CREATE INDEX IF NOT EXISTS idx_documents_workspace_sensitivity
    ON documents(org_id, sensitivity);

ALTER TABLE ai_entities ADD COLUMN IF NOT EXISTS sensitivity TEXT NOT NULL DEFAULT 'internal'
    CHECK (sensitivity IN ('public','internal','confidential','restricted'));
CREATE INDEX IF NOT EXISTS idx_ai_entities_sensitivity
    ON ai_entities(sensitivity);

-- Backfill: normalize any pre-existing 'internal' placeholder (already default)
UPDATE documents SET sensitivity = 'internal' WHERE sensitivity IS NULL OR sensitivity = '';
UPDATE ai_entities SET sensitivity = 'internal' WHERE sensitivity IS NULL OR sensitivity = '';
