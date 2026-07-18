-- 052: MCP access tokens (PE Phase D — export to external AI).
--
-- An external AI client (Claude, an IDE, any MCP client) authenticates to the
-- sirmX MCP endpoint with a long-lived bearer token instead of the 15-minute
-- session JWT. Tokens are per-user AND per-org (they grant exactly one tenant's
-- knowledge), carry explicit scopes (read/ask/export), can expire, and are
-- revocable at any moment. Only the SHA-256 of the token is stored — the raw
-- value is shown once at creation, mirroring password_reset_tokens and
-- org_invitations.
CREATE TABLE IF NOT EXISTS mcp_access_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         VARCHAR(100) NOT NULL,               -- "Claude Desktop", "Cursor"…
    token_hash   TEXT NOT NULL UNIQUE,                -- sha256(raw token)
    scopes       TEXT[] NOT NULL DEFAULT '{read}',    -- read | ask | export
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at   TIMESTAMPTZ,                         -- NULL = no expiry
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

-- The owner's token list (settings page) and the verify path's hash lookup.
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_owner
    ON mcp_access_tokens (user_id, org_id, created_at DESC);
