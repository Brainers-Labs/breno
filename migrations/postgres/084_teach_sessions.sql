-- 084: Teach Breno sessions (ADR-019). A person demonstrates a task (notes,
-- a voice recording or a screen recording with narration); Breno drafts a
-- candidate skill version from it, which then goes through normal review.
-- The recording itself is never stored — only what was drafted and the
-- evidence excerpt the reviewer needs.

CREATE TABLE IF NOT EXISTS teach_sessions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id        UUID REFERENCES users(id) ON DELETE SET NULL,
    -- The skill being improved, or (once drafted) the new skill.
    skill_id       UUID REFERENCES skills(id) ON DELETE CASCADE,
    name           TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'processing',
    stage          TEXT NOT NULL DEFAULT '',
    error          TEXT NOT NULL DEFAULT '',
    result_version INTEGER,
    input          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at    TIMESTAMPTZ,
    CONSTRAINT chk_teach_status CHECK (status IN ('processing', 'drafted', 'failed'))
);
CREATE INDEX IF NOT EXISTS idx_teach_sessions_org ON teach_sessions (org_id, created_at DESC);

ALTER TABLE teach_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE teach_sessions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS teach_sessions_tenant_isolation ON teach_sessions;
CREATE POLICY teach_sessions_tenant_isolation ON teach_sessions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
