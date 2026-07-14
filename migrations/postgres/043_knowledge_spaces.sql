-- 043: Intra-org knowledge spaces + per-object sharing (ADR-010, blueprint 6.1/6.4).
-- RLS remains the org wall; spaces are the app-layer visibility partition.
-- (042 is reserved by the connector-credential encryption branch.)

CREATE TABLE IF NOT EXISTS knowledge_spaces (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL,
    slug        VARCHAR(64) NOT NULL,
    name        VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    -- open: any org member may read (grouping without secrecy)
    -- restricted: members and per-object shares only
    visibility  VARCHAR(12) NOT NULL DEFAULT 'restricted'
                CHECK (visibility IN ('open', 'restricted')),
    created_by  UUID NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_knowledge_spaces_org_slug
    ON knowledge_spaces (org_id, slug)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS knowledge_space_members (
    space_id   UUID NOT NULL REFERENCES knowledge_spaces(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL,
    role       VARCHAR(20) NOT NULL DEFAULT 'viewer'
               CHECK (role IN ('owner', 'contributor', 'viewer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (space_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_space_members_user
    ON knowledge_space_members (user_id);

-- A document belongs to at most one space; NULL = the org commons
-- (org-wide visibility — existing behavior, unchanged by default).
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS space_id UUID REFERENCES knowledge_spaces(id);

CREATE INDEX IF NOT EXISTS idx_documents_space
    ON documents (space_id)
    WHERE space_id IS NOT NULL;

-- Per-object sharing (6.4). v1: read grants of documents to users; the
-- object/subject columns are enums-by-CHECK so the table extends without
-- rework.
CREATE TABLE IF NOT EXISTS knowledge_shares (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL,
    object_type  VARCHAR(20) NOT NULL CHECK (object_type IN ('document')),
    object_id    UUID NOT NULL,
    subject_type VARCHAR(20) NOT NULL CHECK (subject_type IN ('user')),
    subject_id   UUID NOT NULL,
    permission   VARCHAR(12) NOT NULL DEFAULT 'read' CHECK (permission IN ('read')),
    granted_by   UUID NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (object_type, object_id, subject_type, subject_id)
);

CREATE INDEX IF NOT EXISTS idx_knowledge_shares_subject
    ON knowledge_shares (subject_type, subject_id);

-- Tenant isolation: same posture as the other org-scoped tables (H1.1).
ALTER TABLE knowledge_spaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_spaces FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS knowledge_spaces_tenant_isolation ON knowledge_spaces;
CREATE POLICY knowledge_spaces_tenant_isolation ON knowledge_spaces
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE knowledge_shares ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_shares FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS knowledge_shares_tenant_isolation ON knowledge_shares;
CREATE POLICY knowledge_shares_tenant_isolation ON knowledge_shares
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
