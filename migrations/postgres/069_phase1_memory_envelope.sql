-- 069: Phase 1 memory metadata envelope (arch §3)
-- Adds explicit envelope fields per BRENO_ARCHITECTURE_WORKSPACE_MODEL.md §3.
-- No new table, no rename of organizations — extend, don't fork (§1).
-- RLS is defense-in-depth; app layer must be explicit on every write (§3,§4).

ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS workspace_id UUID;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS owner_id UUID;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS source TEXT;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS sensitivity TEXT DEFAULT 'internal';
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS permissions JSONB DEFAULT '{}'::jsonb;
ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS scope TEXT;

-- Backfill: workspace_id mirrors org_id (alias, no new truth source)
UPDATE memory_records SET workspace_id = org_id WHERE workspace_id IS NULL;

-- Derive scope from owning workspace's type for existing rows (best effort)
-- Personal workspaces have account_type='personal', else 'organization'
UPDATE memory_records m SET scope = o.account_type
FROM organizations o WHERE m.org_id = o.id AND m.scope IS NULL;

-- Indexes for workspace-scoped retrieval (arch §4 explicit signature)
CREATE INDEX IF NOT EXISTS idx_memory_records_workspace
    ON memory_records(workspace_id, layer, status);
CREATE INDEX IF NOT EXISTS idx_memory_records_sensitivity
    ON memory_records(org_id, sensitivity) WHERE sensitivity IS NOT NULL;
