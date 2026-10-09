-- 095: asynchronous knowledge exports (Phase 7A).
--
-- An export is no longer a synchronous request that builds a bundle in
-- memory. It is a job: the caller asks for a scope, a worker collects the
-- items and streams a ZIP to object storage, and the caller polls for it and
-- downloads it. That is what makes it possible to export everything a
-- workspace holds without holding it all in memory, and to include the
-- original uploaded files alongside the text.
--
-- The queue follows the pattern migration 089 established for processing
-- jobs, so there is one leasing idiom in the codebase rather than two:
--   * workers claim with FOR UPDATE SKIP LOCKED and hold a lease
--     (lease_expires_at); a worker that dies mid-export stops renewing and
--     the reaper returns the job to the queue;
--   * attempts counts claims; a transient failure re-queues with exponential
--     backoff until max_attempts, a permanent one fails with its reason.
--
-- status:  queued | running | completed | failed | expired | cancelled
-- An expired job is a completed one whose archive has been swept after the
-- download window (7 days); the row survives so the caller can see that the
-- export happened, and request it again.

CREATE TABLE IF NOT EXISTS export_jobs (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- Deleting the requester's account cascades their export jobs: an
    -- archive is a copy of their readable knowledge, so it must not outlive
    -- them.
    requested_by     UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope            TEXT        NOT NULL,
    -- "Download my data": the archive additionally carries the requester's own
    -- account data (profile, sign-in events, sessions, notifications) as
    -- account.json. Only ever legal on a personal export.
    include_account  BOOLEAN     NOT NULL DEFAULT FALSE,
    status           TEXT        NOT NULL DEFAULT 'queued',
    -- Free-form progress for the UI: {phase, items_done, items_total}.
    progress         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    item_count       INT         NOT NULL DEFAULT 0,
    bytes            BIGINT      NOT NULL DEFAULT 0,
    storage_path     TEXT,
    -- sha256 of the archive itself, so a download can be verified.
    sha256           TEXT,
    error            TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at       TIMESTAMPTZ,
    finished_at      TIMESTAMPTZ,
    -- When the archive stops being downloadable; the sweep deletes the
    -- object at this point and marks the job expired.
    expires_at       TIMESTAMPTZ,
    attempts         INT         NOT NULL DEFAULT 0,
    max_attempts     INT         NOT NULL DEFAULT 3,
    next_attempt_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    lease_expires_at TIMESTAMPTZ,
    CONSTRAINT chk_export_jobs_scope  CHECK (scope IN ('personal', 'workspace')),
    CONSTRAINT chk_export_jobs_status CHECK (
        status IN ('queued', 'running', 'completed', 'failed', 'expired', 'cancelled')
    )
);

-- The claim scans due queued jobs oldest-first; the reaper scans live leases.
CREATE INDEX IF NOT EXISTS idx_export_jobs_claim
    ON export_jobs (next_attempt_at, created_at)
    WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_export_jobs_lease
    ON export_jobs (lease_expires_at)
    WHERE status = 'running';
-- The caller's job list, newest first.
CREATE INDEX IF NOT EXISTS idx_export_jobs_requester
    ON export_jobs (requested_by, created_at DESC);
-- The sweep looks for archives past their download window.
CREATE INDEX IF NOT EXISTS idx_export_jobs_expiry
    ON export_jobs (expires_at)
    WHERE status = 'completed' AND storage_path IS NOT NULL;

-- Jobs left running by a worker that died before leases were introduced get a
-- lapsed lease, so the first reaper pass reclaims them.
UPDATE export_jobs
SET lease_expires_at = CURRENT_TIMESTAMP
WHERE status = 'running' AND lease_expires_at IS NULL;

-- Deliberately NOT under RLS, exactly like processing_jobs (the AI work
-- queue) and connector_webhook_routes: an export worker claims its next job
-- *before* any tenant context exists, so a policy keyed on app.current_org
-- would hide every queued job from the only process that can run it. This is
-- the same reason 092 gives for the webhook routes.
--
-- Nothing here is knowledge: the row carries an owner, a scope, progress
-- counters and a storage path — no item titles, no text. What the export
-- *contains* is read through the RLS-protected tables under the requesting
-- caller's identity (see collect.go), so the tenant boundary that matters is
-- enforced where the content is, not here. Every query in jobs.go scopes by
-- org_id or requested_by explicitly.
