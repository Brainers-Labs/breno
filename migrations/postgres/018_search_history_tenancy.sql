-- 018: Tenant-scope search history.
-- search_history had no org_id, so history and feedback endpoints served
-- and mutated rows across organizations.

ALTER TABLE search_history ADD COLUMN IF NOT EXISTS org_id UUID;

-- Backfill existing dev rows to the seed organization so they stay visible.
UPDATE search_history
SET org_id = '00000000-0000-0000-0000-000000000001'
WHERE org_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_search_history_org ON search_history(org_id, created_at DESC);
