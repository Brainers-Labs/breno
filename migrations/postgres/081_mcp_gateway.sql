-- 081: governed MCP gateway (ADR-017). A workspace registers remote MCP
-- servers; their tools are discovered but never exposed automatically (docs
-- 09 §4): each tool stays disabled until an owner or admin enables it with a
-- risk level, and every call runs through policy → approvals → audit as the
-- action "mcp:<server slug>/<tool>".

CREATE TABLE IF NOT EXISTS mcp_servers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    slug                TEXT NOT NULL,
    url                 TEXT NOT NULL,
    -- none: public server. nango: bearer token from one of the workspace's
    -- Nango connections (connectors row), fetched per call, never stored here.
    auth_mode           TEXT NOT NULL DEFAULT 'none',
    connector_id        UUID REFERENCES connectors(id) ON DELETE SET NULL,
    status              TEXT NOT NULL DEFAULT 'active',
    last_error          TEXT NOT NULL DEFAULT '',
    server_info         JSONB NOT NULL DEFAULT '{}'::jsonb,
    tools_refreshed_at  TIMESTAMPTZ,
    created_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_mcp_server_slug CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    CONSTRAINT chk_mcp_server_auth CHECK (
        (auth_mode = 'none' AND connector_id IS NULL) OR (auth_mode = 'nango')),
    CONSTRAINT chk_mcp_server_status CHECK (status IN ('active', 'error', 'disabled')),
    CONSTRAINT uq_mcp_server_slug UNIQUE (org_id, slug)
);

CREATE TABLE IF NOT EXISTS mcp_tools (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    server_id       UUID NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    title           TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    input_schema    JSONB NOT NULL DEFAULT '{}'::jsonb,
    annotations     JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Hash of what was reviewed (description, schema, annotations). A server
    -- changing a tool after review disables it until it is reviewed again.
    definition_hash TEXT NOT NULL,
    enabled         BOOLEAN NOT NULL DEFAULT FALSE,
    risk            TEXT NOT NULL DEFAULT 'high',
    reviewed_hash   TEXT,
    reviewed_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at     TIMESTAMPTZ,
    changed_since_review BOOLEAN NOT NULL DEFAULT FALSE,
    removed_at      TIMESTAMPTZ,
    discovered_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_mcp_tool_risk CHECK (risk IN ('low', 'medium', 'high', 'critical')),
    -- Only a reviewed, current tool can be enabled.
    CONSTRAINT chk_mcp_tool_enabled CHECK (
        NOT enabled OR (reviewed_hash = definition_hash AND removed_at IS NULL)),
    CONSTRAINT uq_mcp_tool UNIQUE (server_id, name)
);

CREATE INDEX IF NOT EXISTS idx_mcp_tools_org ON mcp_tools (org_id) WHERE enabled;

-- Tenant isolation (same mechanism as 023/076/078).
ALTER TABLE mcp_servers ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_servers FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS mcp_servers_tenant_isolation ON mcp_servers;
CREATE POLICY mcp_servers_tenant_isolation ON mcp_servers
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE mcp_tools ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_tools FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS mcp_tools_tenant_isolation ON mcp_tools;
CREATE POLICY mcp_tools_tenant_isolation ON mcp_tools
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

