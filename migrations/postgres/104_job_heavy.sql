-- 104: let the queue tell big documents from small ones.
--
-- A document of several megabytes takes the three workers for minutes (a 5 MB
-- note is about 1,900 sections), and everything added after it waits. The queue
-- now starts at most one "heavy" job at a time, so the other workers keep
-- serving the small ones. The flag lives on the job, not read from `documents`,
-- because the queue claims jobs without a workspace in scope and `documents` is
-- under row-level security.
--
-- Safe on existing data: every existing job is not heavy, which is how they
-- were treated before.
ALTER TABLE processing_jobs ADD COLUMN IF NOT EXISTS heavy BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_processing_jobs_heavy_running
    ON processing_jobs (status) WHERE heavy AND status = 'processing';
