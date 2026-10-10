-- 085: Device tokens for mobile push notifications (Phase 5 remainder).
-- A device belongs to a user, not a workspace — the same phone stays
-- registered as its owner switches between workspaces, since only the
-- notification content (approvals, routine failures) is workspace-scoped.
-- One row per physical install: re-registering the same token just refreshes
-- last_seen_at, and a token that moves to a different account (reinstall,
-- account switch) is reassigned to whoever last registered it — the previous
-- owner's app no longer holds that token to send from once they sign out.

CREATE TABLE IF NOT EXISTS device_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform    TEXT NOT NULL CHECK (platform IN ('ios', 'android')),
    token       TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_device_tokens_token ON device_tokens (token);
CREATE INDEX IF NOT EXISTS idx_device_tokens_user ON device_tokens (user_id);
