-- 041: Collaboration primitives (P6.2/P6.3).
-- knowledge_conflicts: two attributed claims about the same question that
-- disagree. Opened automatically when a correction contradicts an existing
-- one; resolved explicitly by a named user whose resolution becomes the
-- authoritative memory. Nothing is silently overwritten (ADR-009).
-- knowledge_comments: attributed discussion on documents and entities.

CREATE TABLE IF NOT EXISTS knowledge_conflicts (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL,
    question     TEXT NOT NULL,
    claim_a      TEXT NOT NULL,
    author_a     UUID,
    claim_b      TEXT NOT NULL,
    author_b     UUID,
    memory_key_a TEXT,  -- the correction memories behind each claim
    memory_key_b TEXT,
    status       VARCHAR(20) NOT NULL DEFAULT 'open', -- open | resolved
    resolution   TEXT,
    resolved_by  UUID,
    resolved_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_knowledge_conflicts_open
    ON knowledge_conflicts (org_id, created_at DESC)
    WHERE status = 'open';

CREATE TABLE IF NOT EXISTS knowledge_comments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL,
    target_type VARCHAR(20) NOT NULL, -- document | entity | conflict
    target_id   UUID NOT NULL,
    author_id   UUID NOT NULL,
    body        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_knowledge_comments_target
    ON knowledge_comments (org_id, target_type, target_id, created_at);
