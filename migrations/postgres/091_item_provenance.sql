-- 091: Item provenance and source sync (M5 — Phase 5).
--
-- Every item a connection syncs records where it came from, so it can be
-- traced to its source and kept in step with it:
--
--   connection_id      — the connection (connectors.id; native or Nango —
--                        connectors.auth_backend says which) that synced it.
--                        ON DELETE SET NULL: a hard-deleted connection leaves
--                        its items as owned knowledge.
--   source_provider    — the provider that produced it (google_drive, slack…).
--   source_object_type — the sync object type (documents, messages, issues…);
--                        full-listing reconciliation is scoped to it.
--   external_id        — the item's id at the source. (org, connection,
--                        external_id) is unique among live items, so an edit
--                        at the source updates the same item instead of
--                        adding a copy.
--   source_author      — who wrote it at the source.
--   source_created_at / source_updated_at — the source's own timestamps.
--   source_synced_at   — when Breno last saw it at the source.
--   sync_state         — 'synced' (kept in step with the source) or
--                        'detached' (no longer synced: its connection was
--                        removed with "keep items", or someone restored it
--                        after it was deleted at the source). Detached items
--                        are never trashed by a sync.
--   deletion_reason    — why an item is in the trash when no person put it
--                        there: 'source_deleted' (deleted at the source) or
--                        'connection_removed' (its connection was removed
--                        without keeping items). NULL for a person's delete.

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS connection_id      UUID REFERENCES connectors(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS source_provider    TEXT,
    ADD COLUMN IF NOT EXISTS source_object_type TEXT,
    ADD COLUMN IF NOT EXISTS external_id        TEXT,
    ADD COLUMN IF NOT EXISTS source_author      TEXT,
    ADD COLUMN IF NOT EXISTS source_created_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS source_updated_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS source_synced_at   TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sync_state         TEXT,
    ADD COLUMN IF NOT EXISTS deletion_reason    TEXT;

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_sync_state;
ALTER TABLE documents ADD CONSTRAINT chk_documents_sync_state
    CHECK (sync_state IS NULL OR sync_state IN ('synced', 'detached'));

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_deletion_reason;
ALTER TABLE documents ADD CONSTRAINT chk_documents_deletion_reason
    CHECK (deletion_reason IS NULL OR deletion_reason IN ('source_deleted', 'connection_removed'));

-- An external item maps to exactly one live Breno item per connection.
CREATE UNIQUE INDEX IF NOT EXISTS uq_documents_connection_external
    ON documents (org_id, connection_id, external_id)
    WHERE deleted_at IS NULL AND connection_id IS NOT NULL AND external_id IS NOT NULL;

-- A connection's items (reconciliation, connection removal), live or trashed.
CREATE INDEX IF NOT EXISTS idx_documents_connection
    ON documents (org_id, connection_id, source_object_type)
    WHERE connection_id IS NOT NULL;
