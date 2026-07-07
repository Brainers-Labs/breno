-- 023: Row-Level Security as defense-in-depth for tenant isolation.
-- Application-layer WHERE clauses (Fix 4, H1.2) are the first line; RLS makes
-- a *missed* clause fail closed instead of leaking. Policies key off the
-- per-request session variable app.current_org; when it is unset,
-- current_setting(..., true) returns NULL and every row is excluded.

-- 1. Dedicated non-superuser application role. RLS is bypassed for
--    superusers and table owners, so the app must connect as this role for
--    the policies to engage. Password is a dev default — production supplies
--    it via the secret (see infra/k8s/secret.example.yaml).
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'brainers_app') THEN
        CREATE ROLE brainers_app LOGIN PASSWORD 'brainers_app_dev';
    END IF;
END $$;

GRANT USAGE ON SCHEMA public TO brainers_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO brainers_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO brainers_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO brainers_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO brainers_app;

-- 2. documents — org_id is direct.
ALTER TABLE documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE documents FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS documents_tenant_isolation ON documents;
CREATE POLICY documents_tenant_isolation ON documents
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

-- 3. search_history — org_id is direct.
ALTER TABLE search_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE search_history FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS search_history_tenant_isolation ON search_history;
CREATE POLICY search_history_tenant_isolation ON search_history
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

-- 4. evidence — scoped through its document. The subquery itself runs under
--    the documents policy above, so it resolves to the current tenant's docs.
ALTER TABLE evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE evidence FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS evidence_tenant_isolation ON evidence;
CREATE POLICY evidence_tenant_isolation ON evidence
    USING (doc_id IN (SELECT id FROM documents))
    WITH CHECK (doc_id IN (SELECT id FROM documents));

-- 5. evidence_embeddings — scoped through evidence -> documents.
ALTER TABLE evidence_embeddings ENABLE ROW LEVEL SECURITY;
ALTER TABLE evidence_embeddings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS evidence_embeddings_tenant_isolation ON evidence_embeddings;
CREATE POLICY evidence_embeddings_tenant_isolation ON evidence_embeddings
    USING (evidence_id IN (SELECT id FROM evidence))
    WITH CHECK (evidence_id IN (SELECT id FROM evidence));
