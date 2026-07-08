-- 032: Org-scope the trust surface (P2.1 prerequisite).
-- knowledge_conflicts and trust_alerts had no org_id, so the /trust/conflicts
-- and /trust/alerts APIs listed every tenant's rows. Add the column, index it
-- for the list queries, and extend the migration-023 RLS policies to both
-- tables as defense-in-depth behind the new app-layer filters.
-- Legacy rows keep org_id NULL and become invisible to tenant queries —
-- fail closed, consistent with 023.

ALTER TABLE knowledge_conflicts ADD COLUMN IF NOT EXISTS org_id UUID;
CREATE INDEX IF NOT EXISTS idx_knowledge_conflicts_org ON knowledge_conflicts (org_id, status);

ALTER TABLE trust_alerts ADD COLUMN IF NOT EXISTS org_id UUID;
CREATE INDEX IF NOT EXISTS idx_trust_alerts_org ON trust_alerts (org_id, resolved);

ALTER TABLE knowledge_conflicts ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_conflicts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS knowledge_conflicts_tenant_isolation ON knowledge_conflicts;
CREATE POLICY knowledge_conflicts_tenant_isolation ON knowledge_conflicts
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE trust_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE trust_alerts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS trust_alerts_tenant_isolation ON trust_alerts;
CREATE POLICY trust_alerts_tenant_isolation ON trust_alerts
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
