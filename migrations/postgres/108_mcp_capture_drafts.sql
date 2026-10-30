-- 108: MCP capture drafts — the two-phase gate for model-written knowledge.
--
-- Every note proposed over MCP (`capture_note`) lands here as a draft instead
-- of becoming knowledge directly. The connected model shows the draft to its
-- user (title + exact content + visibility); knowledge is created only when
-- the draft is confirmed — either by `capture_confirm` from the same session,
-- or by a member with authority deciding the matching approval
-- (subject type `mcp_capture`) on the web. Nothing else ever executes it.
--
-- Statuses: proposed → confirmed | rejected | expired. A confirm that claims
-- the row and then fails ingestion releases the row back to `proposed` so it
-- can be retried honestly rather than vanishing on a transient failure.

CREATE TABLE IF NOT EXISTS mcp_capture_drafts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL,
    user_id     UUID NOT NULL,
    title       TEXT NOT NULL,
    content     TEXT NOT NULL,
    visibility  TEXT NOT NULL DEFAULT 'workspace',
    status      TEXT NOT NULL DEFAULT 'proposed',
    -- Who proposed it through the wire (e.g. the connecting agent's user
    -- agent). Left empty until provenance threading lands (backflow §1);
    -- never invented.
    client_hint TEXT NOT NULL DEFAULT '',
    approval_id UUID,
    document_id UUID REFERENCES documents (id) ON DELETE SET NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_mcp_capture_drafts_pending
    ON mcp_capture_drafts (org_id, status, expires_at)
    WHERE status = 'proposed';

CREATE INDEX IF NOT EXISTS idx_mcp_capture_drafts_doc
    ON mcp_capture_drafts (document_id) WHERE document_id IS NOT NULL;

ALTER TABLE mcp_capture_drafts ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_capture_drafts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS mcp_capture_drafts_tenant_isolation ON mcp_capture_drafts;
CREATE POLICY mcp_capture_drafts_tenant_isolation ON mcp_capture_drafts
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
