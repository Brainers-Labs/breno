-- 106: demo access links.
--
-- A demo access link signs a visitor straight into one existing, read-only
-- (viewer) member of one workspace, with no login or registration, and works a
-- fixed number of times. It exists so a few named people can explore a prepared
-- workspace. It is not a general sharing feature.
--
--   * the token is high-entropy and only its SHA-256 is stored here; the
--     plaintext is printed once by `demo-access mint` and never kept;
--   * used_count is incremented by a single guarded UPDATE, so concurrent
--     redemptions cannot exceed max_uses (CHECK is a second line of defence);
--   * every redemption attempt, granted or refused, lands in demo_access_uses.
--
-- Neither table has a tenant policy: the link is looked up by its token hash
-- before any workspace is known (like artifact_share_links, 087).

CREATE TABLE IF NOT EXISTS demo_access_links (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash  TEXT NOT NULL UNIQUE,
    label       TEXT NOT NULL DEFAULT '',
    org_id      UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    max_uses    INTEGER NOT NULL DEFAULT 2 CHECK (max_uses BETWEEN 1 AND 100),
    used_count  INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT demo_access_links_used_le_max CHECK (used_count <= max_uses)
);

CREATE TABLE IF NOT EXISTS demo_access_uses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id     UUID NOT NULL REFERENCES demo_access_links (id) ON DELETE CASCADE,
    -- granted | exhausted | expired | revoked | not_viewer
    outcome     TEXT NOT NULL,
    session_id  UUID,
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    used_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_demo_access_uses_link ON demo_access_uses (link_id, used_at);
