-- 096: knowledge imports and the identity that makes them repeatable (Phase 7B).
--
-- An import is an upload from outside Breno — our own archive, an Obsidian
-- vault, a Notion export — read by a worker rather than in the request. It is
-- a job for the same reason an export is: a vault of ten thousand notes does
-- not belong in a request's memory or its timeout. The queue mirrors
-- export_jobs (095) and processing_jobs (089), so the codebase keeps one
-- leasing idiom.
--
-- status:  queued | running | completed | failed | cancelled
-- A completed import keeps its row: the row *is* the report (what was created,
-- what was updated, what was skipped as a duplicate, what could not be taken
-- whole). The uploaded archive itself is swept after the download window; the
-- report is not.

CREATE TABLE IF NOT EXISTS import_jobs (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    requested_by    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- What the caller asked for ('auto' included), and what the archive turned
    -- out to be. Both are kept: "I asked for auto and it read it as notion" is
    -- the answer to most import surprises.
    format          TEXT        NOT NULL DEFAULT 'auto',
    detected_format TEXT,
    filename        TEXT        NOT NULL DEFAULT '',
    -- The uploaded archive in object storage, held only until the import has
    -- read it and the retention window has passed.
    storage_path    TEXT,
    bytes           BIGINT      NOT NULL DEFAULT 0,
    status          TEXT        NOT NULL DEFAULT 'queued',
    progress        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    item_count      INT         NOT NULL DEFAULT 0,
    created_count   INT         NOT NULL DEFAULT 0,
    updated_count   INT         NOT NULL DEFAULT 0,
    skipped_count   INT         NOT NULL DEFAULT 0,
    failed_count    INT         NOT NULL DEFAULT 0,
    -- Things that were readable but not taken whole: an unmapped owner, a
    -- sensitivity label the importer may not set, a file it skipped. The
    -- import succeeded; this is what it wants to tell the caller about.
    warnings        JSONB       NOT NULL DEFAULT '[]'::jsonb,
    error           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    -- When the uploaded archive stops being kept; the sweep deletes the object
    -- and clears storage_path. The row survives with its report.
    expires_at      TIMESTAMPTZ,
    attempts        INT         NOT NULL DEFAULT 0,
    max_attempts    INT         NOT NULL DEFAULT 3,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    lease_expires_at TIMESTAMPTZ,
    CONSTRAINT chk_import_jobs_status CHECK (
        status IN ('queued', 'running', 'completed', 'failed', 'cancelled')
    )
);

CREATE INDEX IF NOT EXISTS idx_import_jobs_claim
    ON import_jobs (next_attempt_at, created_at)
    WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_import_jobs_lease
    ON import_jobs (lease_expires_at)
    WHERE status = 'running';
CREATE INDEX IF NOT EXISTS idx_import_jobs_requester
    ON import_jobs (requested_by, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_import_jobs_expiry
    ON import_jobs (expires_at)
    WHERE storage_path IS NOT NULL;

-- Deliberately NOT under RLS, exactly like export_jobs (095), processing_jobs
-- (089) and connector_webhook_routes (092): a worker claims its next job
-- before any tenant context exists. Every query in jobs.go scopes by org_id or
-- requested_by explicitly, and the row holds no knowledge — a format, a
-- storage path, counters and warnings.

-- ---------------------------------------------------------------------------
-- imported_from: where an imported item came from, and what makes importing
-- the same archive twice a no-op.
--
-- The pair (source workspace, source item) is the identity of an item *in the
-- place it was exported from*. Holding it on the document is what turns a
-- re-import into an update of the item that is already there instead of a
-- second copy of it — the difference between a restore and a mess.
--
-- The columns live on documents rather than in a side table so the lookup is
-- the same read the importer already makes, and so a deleted item's identity
-- goes with it. A vault or a Notion export has no workspace id; those sources
-- use the item column alone with a synthetic key ("obsidian:notes/x.md").

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS imported_from_workspace_id UUID,
    ADD COLUMN IF NOT EXISTS imported_from_item_id      TEXT;

-- Unique per workspace, so one source item can exist once. The COALESCE is
-- what makes the index apply to a vault import too: NULLs are distinct in a
-- unique index, and every one of those rows would otherwise be unconstrained.
-- Partial on deleted_at IS NULL so deleting an imported item and importing the
-- archive again restores it, rather than colliding with the row the user
-- threw away.
CREATE UNIQUE INDEX IF NOT EXISTS uq_documents_imported_from
    ON documents (
        org_id,
        COALESCE(imported_from_workspace_id, '00000000-0000-0000-0000-000000000000'::uuid),
        imported_from_item_id
    )
    WHERE imported_from_item_id IS NOT NULL AND deleted_at IS NULL;

-- The importer's lookup: "have I already imported this item from there?"
CREATE INDEX IF NOT EXISTS idx_documents_imported_from
    ON documents (org_id, imported_from_workspace_id)
    WHERE imported_from_item_id IS NOT NULL AND deleted_at IS NULL;
