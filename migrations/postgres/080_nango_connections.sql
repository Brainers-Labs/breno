-- 080: Connections through self-hosted Nango (ADR-015).
--
-- A workspace's connection to a third-party app is still a row in
-- `connectors`, so sync, actions and the UI see one list. Nango-backed rows
-- hold only Nango's connection id and integration key: the third-party tokens
-- live (encrypted, refreshed) in Nango, never in Breno.

ALTER TABLE connectors ADD COLUMN IF NOT EXISTS auth_backend TEXT NOT NULL DEFAULT 'native';
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS nango_connection_id TEXT;
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS nango_integration TEXT;
ALTER TABLE connectors ADD COLUMN IF NOT EXISTS connected_by UUID REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE connectors DROP CONSTRAINT IF EXISTS chk_connector_auth_backend;
ALTER TABLE connectors ADD CONSTRAINT chk_connector_auth_backend CHECK (
    (auth_backend = 'native' AND nango_connection_id IS NULL)
    OR (auth_backend = 'nango' AND nango_connection_id IS NOT NULL AND nango_integration IS NOT NULL));

-- One row per Nango connection per workspace (reconciliation is idempotent).
CREATE UNIQUE INDEX IF NOT EXISTS uq_connectors_nango
    ON connectors (org_id, nango_integration, nango_connection_id) WHERE auth_backend = 'nango';
