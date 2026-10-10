-- 076: Row-level security for the tables that hold a workspace's memory,
-- decisions, actions and connector secrets — defense in depth under the
-- application's own org filters (same mechanism as 023: policies key off
-- app.current_org, set per connection from the request/worker context, and
-- exclude every row when it is unset).
--
-- Code that works across workspaces (memory maintenance, obligation alerts,
-- connector sync) scopes each unit of work to its org; see
-- postgres.ScopeToOrg / postgres.WithOrgID.

ALTER TABLE memory_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE memory_records FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS memory_records_tenant_isolation ON memory_records;
CREATE POLICY memory_records_tenant_isolation ON memory_records
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE decision_memory ENABLE ROW LEVEL SECURITY;
ALTER TABLE decision_memory FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS decision_memory_tenant_isolation ON decision_memory;
CREATE POLICY decision_memory_tenant_isolation ON decision_memory
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE actions ENABLE ROW LEVEL SECURITY;
ALTER TABLE actions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS actions_tenant_isolation ON actions;
CREATE POLICY actions_tenant_isolation ON actions
    USING (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE connector_credentials ENABLE ROW LEVEL SECURITY;
ALTER TABLE connector_credentials FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS connector_credentials_tenant_isolation ON connector_credentials;
CREATE POLICY connector_credentials_tenant_isolation ON connector_credentials
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

-- A person gets one briefing per workspace per day (one product: the same
-- person can belong to several workspaces).
ALTER TABLE daily_briefings DROP CONSTRAINT IF EXISTS uq_daily_briefings_user_date;
ALTER TABLE daily_briefings DROP CONSTRAINT IF EXISTS uq_daily_briefings_org_user_date;
ALTER TABLE daily_briefings ADD CONSTRAINT uq_daily_briefings_org_user_date
    UNIQUE (org_id, user_id, briefing_date);
