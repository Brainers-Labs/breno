-- 092: durable connector sync queue (M5 scheduler/backfill, M9 scale).
--
-- sync_jobs becomes the queue every connection (native and Nango-backed)
-- syncs through:
--   * Queued jobs are claimed by a bounded worker pool on every API replica
--     with FOR UPDATE SKIP LOCKED, under a lease (lease_expires_at) the
--     worker renews. A worker that dies stops renewing; the reaper puts the
--     job back in the queue and the next run resumes from the per-kind
--     checkpoints (sync_checkpoints) and the job's progress.
--   * At most one Running and one Queued job per connection (partial unique
--     indexes), so enqueueing is idempotent: a schedule tick, a webhook burst
--     or a "Sync now" while a job waits all coalesce into that one job.
--   * attempts counts claims of the current batch; next_attempt_at defers a
--     retry (exponential backoff, or the provider's Retry-After).
--   * batches counts the batches a backfill has run: a job whose provider
--     reports more pages is re-queued at once with its cursor saved, so a
--     large source drains across batches without monopolising a worker.
--   * progress records, per object kind, whether it is done, its item and
--     failure counts and its last error — the per-kind summary behind the
--     PartiallyFailed state.
--
-- state moves from the sync_job_state enum to TEXT + CHECK: adding the
-- PartiallyFailed value to the enum could not be used in this same
-- (single-transaction) migration.

ALTER TABLE sync_jobs ALTER COLUMN state DROP DEFAULT;
ALTER TABLE sync_jobs ALTER COLUMN state TYPE TEXT USING state::text;
ALTER TABLE sync_jobs ALTER COLUMN state SET DEFAULT 'Queued';
ALTER TABLE sync_jobs DROP CONSTRAINT IF EXISTS chk_sync_jobs_state;
ALTER TABLE sync_jobs ADD CONSTRAINT chk_sync_jobs_state CHECK (state IN (
    'Pending', 'Queued', 'Running', 'Retrying', 'Completed', 'PartiallyFailed',
    'Cancelled', 'Failed', 'TimedOut'));
DROP TYPE IF EXISTS sync_job_state;

ALTER TABLE sync_jobs
    ADD COLUMN IF NOT EXISTS provider         TEXT        NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS triggered_by     TEXT        NOT NULL DEFAULT 'schedule',
    ADD COLUMN IF NOT EXISTS priority         INT         NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS attempts         INT         NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_attempts     INT         NOT NULL DEFAULT 5,
    ADD COLUMN IF NOT EXISTS batches          INT         NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS next_attempt_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS worker_id        TEXT,
    ADD COLUMN IF NOT EXISTS progress         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS updated_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP;

ALTER TABLE sync_jobs DROP CONSTRAINT IF EXISTS chk_sync_jobs_trigger;
ALTER TABLE sync_jobs ADD CONSTRAINT chk_sync_jobs_trigger
    CHECK (triggered_by IN ('schedule', 'manual', 'webhook'));

UPDATE sync_jobs j SET provider = c.provider_name
FROM connectors c WHERE c.id = j.connector_id AND j.provider = '';

-- Jobs left in flight by the old fire-and-forget engine died with their
-- process; nothing will ever finish them. Close them out (the next scheduled
-- sync resumes from the saved checkpoints) so the one-per-connection
-- indexes below can be built.
UPDATE sync_jobs
SET state = 'Cancelled',
    error_message = COALESCE(error_message, 'Interrupted before the durable sync queue; the next sync resumes from the saved checkpoint.'),
    finished_at = COALESCE(finished_at, CURRENT_TIMESTAMP),
    updated_at = CURRENT_TIMESTAMP
WHERE state IN ('Pending', 'Queued', 'Running', 'Retrying');

-- One running and one waiting job per connection.
CREATE UNIQUE INDEX IF NOT EXISTS uq_sync_jobs_one_running ON sync_jobs (connector_id) WHERE state = 'Running';
CREATE UNIQUE INDEX IF NOT EXISTS uq_sync_jobs_one_queued  ON sync_jobs (connector_id) WHERE state = 'Queued';
-- The claim scans due queued jobs; the reaper scans leases.
CREATE INDEX IF NOT EXISTS idx_sync_jobs_claim ON sync_jobs (next_attempt_at) WHERE state = 'Queued';
CREATE INDEX IF NOT EXISTS idx_sync_jobs_lease ON sync_jobs (lease_expires_at) WHERE state = 'Running';
-- Recent jobs of a connection (activity, last sync) — replaces the
-- connector-only index.
CREATE INDEX IF NOT EXISTS idx_sync_jobs_connector_created ON sync_jobs (connector_id, created_at DESC);
DROP INDEX IF EXISTS idx_sync_jobs_connector;
-- Retention sweeps of finished jobs.
CREATE INDEX IF NOT EXISTS idx_sync_jobs_finished ON sync_jobs (finished_at) WHERE finished_at IS NOT NULL;

-- sync_logs: read newest-first per connection, swept by age, and deleted
-- with their job (ON DELETE CASCADE needs the job_id index).
CREATE INDEX IF NOT EXISTS idx_sync_logs_connector_created ON sync_logs (connector_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sync_logs_created ON sync_logs (created_at);
CREATE INDEX IF NOT EXISTS idx_sync_logs_job ON sync_logs (job_id) WHERE job_id IS NOT NULL;

-- Resumable paging cursors (page tokens, next links) outgrow 255 chars.
ALTER TABLE sync_checkpoints ALTER COLUMN checkpoint_value TYPE TEXT;

-- The schedule: when a connection last finished a sync and how many syncs
-- in a row have failed. A connection is due once its policy interval —
-- stretched exponentially (capped) after consecutive failures — has passed
-- since last_sync_at.
ALTER TABLE connectors
    ADD COLUMN IF NOT EXISTS last_sync_at  TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sync_failures INT NOT NULL DEFAULT 0;

UPDATE connectors c SET last_sync_at = j.last_created
FROM (SELECT connector_id, MAX(created_at) AS last_created FROM sync_jobs GROUP BY connector_id) j
WHERE j.connector_id = c.id AND c.last_sync_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_connectors_schedulable ON connectors (last_sync_at)
    WHERE enabled AND deleted_at IS NULL
      AND sync_policy IN ('Realtime', 'EveryMinute', 'EveryHour', 'EveryDay');

-- Webhook routing: which connection an incoming provider event belongs to
-- (Slack team id, GitHub repository or installation). Filled by the sync
-- engine from what a provider learns while syncing, plus each connection's
-- own settings. Not under RLS on purpose, like zoom_accounts: a webhook has
-- to resolve the tenant before any tenant context exists.
CREATE TABLE IF NOT EXISTS connector_webhook_routes (
    provider     TEXT        NOT NULL,
    route_key    TEXT        NOT NULL,
    connector_id UUID        NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    org_id       UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (provider, route_key, connector_id),
    CONSTRAINT chk_webhook_route_key CHECK (route_key <> '' AND length(route_key) <= 300)
);
CREATE INDEX IF NOT EXISTS idx_connector_webhook_routes_connector ON connector_webhook_routes (connector_id);

INSERT INTO connector_webhook_routes (provider, route_key, connector_id, org_id)
SELECT 'github', 'repo:' || lower(cc.config->>'repository'), c.id, c.org_id
FROM connectors c JOIN connector_configurations cc ON cc.connector_id = c.id
WHERE c.deleted_at IS NULL AND COALESCE(cc.config->>'repository', '') LIKE '%/%'
  AND (c.provider_name = 'github' OR c.provider_name LIKE 'github-%')
ON CONFLICT DO NOTHING;

INSERT INTO connector_webhook_routes (provider, route_key, connector_id, org_id)
SELECT 'slack', 'team:' || (cc.config->>'team_id'), c.id, c.org_id
FROM connectors c JOIN connector_configurations cc ON cc.connector_id = c.id
WHERE c.deleted_at IS NULL AND COALESCE(cc.config->>'team_id', '') <> '' AND c.provider_name = 'slack'
ON CONFLICT DO NOTHING;
