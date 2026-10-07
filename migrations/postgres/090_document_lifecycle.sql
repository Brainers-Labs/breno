-- 090: Knowledge item lifecycle (M2 — Phase 4).
--
-- Ownership and private items
--   documents.created_by  — the user who added the item. NULL for legacy rows
--                           and for connector items whose connection has no
--                           known creator. ON DELETE SET NULL: a private item
--                           whose owner is erased becomes readable by nobody
--                           (the read rule fails closed) until purged.
--   documents.visibility  — 'workspace' (default; the space + label rule
--                           applies) or 'private' (readable by created_by only,
--                           on top of the space + label rule —
--                           spaces.DocReadPredicate).
--
-- Original file metadata
--   original_filename, mime_type, size_bytes, source_type
--   (upload|note|link|meeting|voice|photo|import|connector).
--
-- Trash
--   deleted_at already marks a trashed item; deleted_by records who trashed it.
--   Items stay restorable for 30 days, then the hygiene sweep purges them
--   (unless the workspace is under legal hold).
--
-- Versions
--   document_versions keeps the previous text of a note each time its content
--   is edited or a version is restored.
--
-- Purge safety
--   Hard-deleting a document cascades to its evidence, chunks, jobs, entity
--   mentions and relationships (migrations 003/006/034). Three references to
--   those rows were not cascading and blocked the delete; they now null out:
--     relationship_candidates.anchor_mention_a/b → ai_entities   (038)
--     ai_relationships.superseded_by            → ai_relationships (036)
--     canonical_entities.merged_into            → canonical_entities (037)
--     ai_entities.canonical_id                  → canonical_entities (035)

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS visibility        TEXT NOT NULL DEFAULT 'workspace',
    ADD COLUMN IF NOT EXISTS original_filename TEXT,
    ADD COLUMN IF NOT EXISTS mime_type         TEXT,
    ADD COLUMN IF NOT EXISTS size_bytes        BIGINT,
    ADD COLUMN IF NOT EXISTS source_type       TEXT,
    ADD COLUMN IF NOT EXISTS deleted_by        UUID;

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_visibility;
ALTER TABLE documents ADD CONSTRAINT chk_documents_visibility
    CHECK (visibility IN ('workspace', 'private'));

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_source_type;
ALTER TABLE documents ADD CONSTRAINT chk_documents_source_type
    CHECK (source_type IS NULL OR source_type IN
           ('upload', 'note', 'link', 'meeting', 'voice', 'photo', 'import', 'connector'));

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_size_bytes;
ALTER TABLE documents ADD CONSTRAINT chk_documents_size_bytes
    CHECK (size_bytes IS NULL OR size_bytes >= 0);

CREATE INDEX IF NOT EXISTS idx_documents_created_by
    ON documents (org_id, created_by) WHERE created_by IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_documents_trash
    ON documents (org_id, deleted_at) WHERE deleted_at IS NOT NULL;

-- Backfill what can be known about existing rows.
UPDATE documents SET source_type = 'link'
WHERE source_type IS NULL AND source_url IS NOT NULL AND source_url <> '';

UPDATE documents d SET source_type = 'meeting',
       created_by = COALESCE(d.created_by,
                             (SELECT u.id FROM users u WHERE u.id = m.created_by))
FROM meetings m
WHERE m.document_id = d.id AND d.source_type IS NULL;

-- Non-cascading references that blocked a document purge.
ALTER TABLE relationship_candidates DROP CONSTRAINT IF EXISTS relationship_candidates_anchor_mention_a_fkey;
ALTER TABLE relationship_candidates ADD CONSTRAINT relationship_candidates_anchor_mention_a_fkey
    FOREIGN KEY (anchor_mention_a) REFERENCES ai_entities(id) ON DELETE SET NULL;
ALTER TABLE relationship_candidates DROP CONSTRAINT IF EXISTS relationship_candidates_anchor_mention_b_fkey;
ALTER TABLE relationship_candidates ADD CONSTRAINT relationship_candidates_anchor_mention_b_fkey
    FOREIGN KEY (anchor_mention_b) REFERENCES ai_entities(id) ON DELETE SET NULL;

ALTER TABLE ai_relationships DROP CONSTRAINT IF EXISTS ai_relationships_superseded_by_fkey;
ALTER TABLE ai_relationships ADD CONSTRAINT ai_relationships_superseded_by_fkey
    FOREIGN KEY (superseded_by) REFERENCES ai_relationships(id) ON DELETE SET NULL;

ALTER TABLE canonical_entities DROP CONSTRAINT IF EXISTS canonical_entities_merged_into_fkey;
ALTER TABLE canonical_entities ADD CONSTRAINT canonical_entities_merged_into_fkey
    FOREIGN KEY (merged_into) REFERENCES canonical_entities(id) ON DELETE SET NULL;

ALTER TABLE ai_entities DROP CONSTRAINT IF EXISTS ai_entities_canonical_id_fkey;
ALTER TABLE ai_entities ADD CONSTRAINT ai_entities_canonical_id_fkey
    FOREIGN KEY (canonical_id) REFERENCES canonical_entities(id) ON DELETE SET NULL;

-- Note versions: the text a note had before each edit (or version restore).
CREATE TABLE IF NOT EXISTS document_versions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    doc_id       UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    version      INT  NOT NULL,
    text         TEXT NOT NULL,
    content_json JSONB,
    edited_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (doc_id, version)
);

ALTER TABLE document_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_versions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS document_versions_tenant_isolation ON document_versions;
CREATE POLICY document_versions_tenant_isolation ON document_versions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
