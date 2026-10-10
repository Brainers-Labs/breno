-- 093: OAuth 2.1 authorization server for remote MCP clients.
--
-- Claude.ai / Claude Desktop custom connectors and ChatGPT connectors add
-- Breno as a remote MCP server by URL and sign in with OAuth (MCP
-- authorization spec 2025-06-18): they discover Breno's authorization server
-- from protected-resource metadata, register themselves (RFC 7591), send the
-- user through an authorization-code + PKCE flow with a consent screen, and
-- exchange the code for tokens.
--
-- Access tokens ARE ordinary mcp_access_tokens rows (sirmx_mcp_*, hashed,
-- short TTL), linked to the grant they came from, so the MCP transport's
-- existing verification (membership, erasure, workspace deletion) applies
-- unchanged. Everything secret here (client secrets, codes, refresh tokens,
-- the consent nonce) is stored as a SHA-256 hash only.

-- Registered clients (RFC 7591). Public clients (PKCE only) have no secret.
CREATE TABLE IF NOT EXISTS oauth_clients (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id                   TEXT NOT NULL UNIQUE,
    client_secret_hash          TEXT,                               -- NULL for public clients
    client_name                 VARCHAR(100) NOT NULL,
    client_uri                  TEXT,
    redirect_uris               TEXT[] NOT NULL,
    token_endpoint_auth_method  TEXT NOT NULL DEFAULT 'none',
    grant_types                 TEXT[] NOT NULL DEFAULT '{authorization_code,refresh_token}',
    response_types              TEXT[] NOT NULL DEFAULT '{code}',
    scope                       TEXT,
    software_id                 TEXT,
    software_version            TEXT,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_oauth_client_auth_method
        CHECK (token_endpoint_auth_method IN ('none', 'client_secret_post', 'client_secret_basic')),
    CONSTRAINT chk_oauth_client_secret
        CHECK ((token_endpoint_auth_method = 'none') = (client_secret_hash IS NULL)),
    CONSTRAINT chk_oauth_client_redirects CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10)
);

-- A pending /oauth/authorize request waiting for the user's consent in the
-- web app. The browser carries only an opaque handle (stored hashed). The
-- first signed-in user to open it claims it (user_id), and every consent view
-- mints a fresh nonce the approve/deny call must echo (CSRF binding).
CREATE TABLE IF NOT EXISTS oauth_authorization_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    handle_hash         TEXT NOT NULL UNIQUE,
    client_id           UUID NOT NULL REFERENCES oauth_clients(id) ON DELETE CASCADE,
    redirect_uri        TEXT NOT NULL,
    redirect_uri_given  BOOLEAN NOT NULL DEFAULT TRUE,
    scopes              TEXT[] NOT NULL,
    state               TEXT,
    code_challenge      TEXT NOT NULL,
    resource            TEXT NOT NULL,
    user_id             UUID REFERENCES users(id) ON DELETE CASCADE,
    nonce_hash          TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at          TIMESTAMPTZ NOT NULL,
    completed_at        TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_oauth_requests_expires ON oauth_authorization_requests (expires_at);

-- What the user approved: one client, one workspace, a set of scopes. Revoking
-- a grant kills its refresh tokens and every access token minted from it.
CREATE TABLE IF NOT EXISTS oauth_grants (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id     UUID NOT NULL REFERENCES oauth_clients(id) ON DELETE CASCADE,
    org_id        UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scopes        TEXT[] NOT NULL,
    resource      TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at  TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    revoke_reason TEXT
);
CREATE INDEX IF NOT EXISTS idx_oauth_grants_user ON oauth_grants (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_oauth_grants_org_user ON oauth_grants (org_id, user_id);

-- One-time authorization codes (TTL <= 60s), bound to the grant, the exact
-- redirect_uri, the PKCE challenge and the resource.
CREATE TABLE IF NOT EXISTS oauth_authorization_codes (
    code_hash           TEXT PRIMARY KEY,
    grant_id            UUID NOT NULL REFERENCES oauth_grants(id) ON DELETE CASCADE,
    client_id           UUID NOT NULL REFERENCES oauth_clients(id) ON DELETE CASCADE,
    redirect_uri        TEXT NOT NULL,
    redirect_uri_given  BOOLEAN NOT NULL DEFAULT TRUE,
    code_challenge      TEXT NOT NULL,
    resource            TEXT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at          TIMESTAMPTZ NOT NULL,
    used_at             TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_oauth_codes_grant ON oauth_authorization_codes (grant_id);

-- Rotating refresh tokens: each use marks the token used and issues a new
-- one; presenting a used token again revokes the whole grant.
CREATE TABLE IF NOT EXISTS oauth_refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    grant_id    UUID NOT NULL REFERENCES oauth_grants(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    revoked_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_oauth_refresh_grant ON oauth_refresh_tokens (grant_id);

-- OAuth-minted access tokens point at their grant; manual tokens leave it NULL.
ALTER TABLE mcp_access_tokens
    ADD COLUMN IF NOT EXISTS oauth_grant_id UUID REFERENCES oauth_grants(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_oauth_grant
    ON mcp_access_tokens (oauth_grant_id) WHERE oauth_grant_id IS NOT NULL;
