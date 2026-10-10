-- 094: remove the unused workspace service-account key tables (008).
--
-- Nothing ever created a service account or key, and the X-API-Key branch
-- in the auth middleware that read them is gone (it also queried a
-- service_account_permissions table that never existed). Programmatic access
-- uses personal access tokens (mcp_access_tokens): bound to one member, scoped,
-- and revoked with the member's access. Both tables are empty.
DROP TABLE IF EXISTS service_account_keys;
DROP TABLE IF EXISTS service_accounts;
