-- 089: reliable ingestion — job leasing, automatic retry with backoff, the
-- searchable-but-not-enriched outcome, and per-workspace Zoom account mapping.
--
-- processing_jobs becomes a proper work queue:
--   * Workers claim with FOR UPDATE SKIP LOCKED and hold a lease
--     (lease_expires_at). A worker that dies mid-job stops renewing; the
--     reaper puts the job back in the queue once the lease lapses.
--   * attempts counts claims; a transient failure re-queues the job with
--     next_attempt_at pushed out by exponential backoff until max_attempts,
--     a permanent failure (or the last attempt) marks it failed with a reason.
--   * force_capture makes the next run re-fetch a URL capture even though
--     evidence from an earlier fetch exists (manual Retry re-runs the full
--     path; automatic retries resume after a capture that already succeeded,
--     so a transient embedding outage never re-downloads/re-transcribes).
--   * enrichment_warning records an enrichment (entities/summary/tags)
--     failure on a job whose chunks were embedded: the document is completed
--     and searchable, just not enriched.

ALTER TABLE processing_jobs
    ADD COLUMN IF NOT EXISTS attempts           INT         NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_attempts       INT         NOT NULL DEFAULT 5,
    ADD COLUMN IF NOT EXISTS next_attempt_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN IF NOT EXISTS lease_expires_at   TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS force_capture      BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS enrichment_warning TEXT;

-- Jobs stuck in 'processing' from before leases existed get a lapsed lease so
-- the first reaper pass reclaims them.
UPDATE processing_jobs
SET lease_expires_at = CURRENT_TIMESTAMP
WHERE status = 'processing' AND lease_expires_at IS NULL;

-- The claim scans due queued jobs oldest-first; the reaper scans leases.
CREATE INDEX IF NOT EXISTS idx_processing_jobs_claim
    ON processing_jobs (next_attempt_at, created_at)
    WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_processing_jobs_lease
    ON processing_jobs (lease_expires_at)
    WHERE status = 'processing';

-- Zoom: one Zoom account belongs to exactly one workspace, and a workspace
-- links at most one Zoom account. The recording.completed webhook carries the
-- Zoom account_id and is routed through this table; an unmapped account is
-- rejected (the old single ZOOM_MEETING_ORG_ID default is gone).
--
-- Not under RLS on purpose, like processing_jobs: the webhook must resolve the
-- tenant from the account id before any tenant context exists. Reads/writes
-- from the settings API are always filtered by the caller's org_id.
CREATE TABLE IF NOT EXISTS zoom_accounts (
    account_id  TEXT        PRIMARY KEY,
    org_id      UUID        NOT NULL UNIQUE REFERENCES organizations(id) ON DELETE CASCADE,
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_zoom_account_id CHECK (account_id <> '' AND length(account_id) <= 128)
);
