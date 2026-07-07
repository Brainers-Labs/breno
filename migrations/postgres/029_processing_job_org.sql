-- 029: carry the owning tenant on processing_jobs.
--
-- The AI pipeline worker polls processing_jobs (a non-RLS table) and then reads
-- evidence/documents, which ARE under Row-Level Security (migration 023). To set
-- app.current_org before those reads, the worker needs the tenant without first
-- reading an RLS-protected row. Storing org_id on the job breaks that
-- chicken-and-egg so RLS enforcement can be turned on without starving the
-- background pipeline.

ALTER TABLE processing_jobs ADD COLUMN IF NOT EXISTS org_id UUID;

-- Backfill from the owning document.
UPDATE processing_jobs pj
SET org_id = d.org_id
FROM documents d
WHERE pj.doc_id = d.id AND pj.org_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_processing_jobs_org_id ON processing_jobs(org_id);
