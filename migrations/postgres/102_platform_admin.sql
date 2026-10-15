-- 102: the internal platform-admin portal (ADR-020).
--
-- The Breno team needs to see how the platform is doing across every workspace:
-- who is using it, whether ingestion and payments are healthy, what is failing.
-- Row-Level Security (023, 100) correctly stops the API's own role from reading
-- across tenants, so this is done on purpose and narrowly:
--
--   * platform administrators are their own table, with their own sessions and
--     an append-only audit of everything they do (like audit_logs, 101);
--   * a separate login role, brainers_platform, can only SELECT from a fixed set
--     of views that expose metadata and aggregates, never document text,
--     answers, chat or graph content, plus read and write on the platform_*
--     tables below. It has no grant on any tenant table, and no BYPASSRLS;
--   * the views are owned by the migrating superuser, so they read across
--     tenants without the role needing to.
--
-- Suspending a workspace and granting coins are not done by this role: the API
-- does them through its normal services, scoped to the one workspace, after the
-- administrator has re-authenticated and given a reason.

-- ---------------------------------------------------------------------------
-- administrators
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS platform_admins (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email                TEXT NOT NULL,
    name                 TEXT NOT NULL DEFAULT '',
    password_hash        TEXT NOT NULL,
    -- viewer: read-only monitoring. operator: also support and billing actions.
    role                 TEXT NOT NULL DEFAULT 'viewer' CHECK (role IN ('viewer', 'operator')),
    must_change_password BOOLEAN NOT NULL DEFAULT TRUE,
    -- two-factor is mandatory: an admin with no secret cannot get a session
    mfa_secret_enc       BYTEA,
    mfa_pending_enc      BYTEA,
    mfa_enabled_at       TIMESTAMPTZ,
    recovery_hashes      TEXT[] NOT NULL DEFAULT '{}',
    failed_logins        INTEGER NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    last_login_at        TIMESTAMPTZ,
    disabled_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_platform_admins_email ON platform_admins (lower(email));

CREATE TABLE IF NOT EXISTS platform_admin_sessions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id     UUID NOT NULL REFERENCES platform_admins (id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    ip           TEXT NOT NULL DEFAULT '',
    user_agent   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    revoked_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_platform_admin_sessions_admin ON platform_admin_sessions (admin_id);

-- The password step of sign-in hands back a short-lived challenge; the second
-- factor (or enrolling one) turns it into a session.
CREATE TABLE IF NOT EXISTS platform_admin_challenges (
    token_hash TEXT PRIMARY KEY,
    admin_id   UUID NOT NULL REFERENCES platform_admins (id) ON DELETE CASCADE,
    purpose    TEXT NOT NULL CHECK (purpose IN ('mfa', 'enroll')),
    attempts   INTEGER NOT NULL DEFAULT 0,
    ip         TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- the admin audit: append-only, for every role, the owner included
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS platform_admin_audit (
    id          BIGSERIAL PRIMARY KEY,
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    admin_id    UUID,
    admin_email TEXT NOT NULL DEFAULT '',
    action      TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    outcome     TEXT NOT NULL DEFAULT 'ok',
    detail      JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip          TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_platform_admin_audit_at ON platform_admin_audit (at DESC);

CREATE OR REPLACE FUNCTION platform_admin_audit_append_only() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'platform_admin_audit is append-only: % is not allowed', TG_OP
        USING ERRCODE = '42501';
END;
$$;

DROP TRIGGER IF EXISTS platform_admin_audit_no_update_delete ON platform_admin_audit;
CREATE TRIGGER platform_admin_audit_no_update_delete
    BEFORE UPDATE OR DELETE ON platform_admin_audit
    FOR EACH ROW EXECUTE FUNCTION platform_admin_audit_append_only();

DROP TRIGGER IF EXISTS platform_admin_audit_no_truncate ON platform_admin_audit;
CREATE TRIGGER platform_admin_audit_no_truncate
    BEFORE TRUNCATE ON platform_admin_audit
    FOR EACH STATEMENT EXECUTE FUNCTION platform_admin_audit_append_only();

-- ---------------------------------------------------------------------------
-- a workspace can be suspended by the team (abuse, non-payment, a security hold)
-- ---------------------------------------------------------------------------

ALTER TABLE organizations ADD COLUMN IF NOT EXISTS suspended_at     TIMESTAMPTZ;
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS suspended_reason TEXT;

-- ---------------------------------------------------------------------------
-- messages from the public contact form, so none is lost with an email provider
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS contact_messages (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL,
    topic      TEXT NOT NULL DEFAULT '',
    message    TEXT NOT NULL,
    ip         TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    handled_at TIMESTAMPTZ,
    handled_by TEXT
);
CREATE INDEX IF NOT EXISTS idx_contact_messages_created ON contact_messages (created_at DESC);

-- ---------------------------------------------------------------------------
-- the read model: metadata and aggregates only
-- ---------------------------------------------------------------------------

CREATE OR REPLACE VIEW platform_workspaces_v WITH (security_barrier = true) AS
SELECT o.id,
       o.name,
       o.account_type,
       o.plan,
       o.created_at,
       o.suspended_at,
       o.suspended_reason,
       o.deletion_scheduled_for,
       CASE WHEN o.deletion_scheduled_for IS NOT NULL THEN 'deleting'
            WHEN o.suspended_at IS NOT NULL THEN 'suspended'
            ELSE 'active' END AS status,
       (SELECT count(*) FROM organization_members m WHERE m.org_id = o.id AND m.deleted_at IS NULL) AS members,
       (SELECT count(*) FROM documents d WHERE d.org_id = o.id AND d.deleted_at IS NULL) AS documents,
       (SELECT count(*) FROM connectors c WHERE c.org_id = o.id AND c.deleted_at IS NULL) AS sources,
       COALESCE((SELECT w.balance FROM coin_wallets w WHERE w.org_id = o.id), 0) AS coin_balance,
       COALESCE((SELECT sum(l.amount) FROM coin_ledger l WHERE l.org_id = o.id AND l.kind = 'purchase'), 0) AS coins_purchased,
       COALESCE((SELECT sum(u.quantity) FROM usage_events u WHERE u.org_id = o.id AND u.metric = 'rag_query' AND u.created_at > now() - interval '30 days'), 0) AS questions_30d,
       GREATEST((SELECT max(u.created_at) FROM usage_events u WHERE u.org_id = o.id),
                (SELECT max(d.updated_at) FROM documents d WHERE d.org_id = o.id)) AS last_active_at
FROM organizations o
WHERE o.deleted_at IS NULL;

CREATE OR REPLACE VIEW platform_users_v WITH (security_barrier = true) AS
SELECT u.id,
       u.email,
       u.name,
       u.status,
       u.created_at,
       u.last_login,
       u.login_count,
       (u.mfa_enabled_at IS NOT NULL) AS mfa_enabled,
       (u.email_verified_at IS NOT NULL) AS email_verified,
       (SELECT count(*) FROM organization_members m WHERE m.user_id = u.id AND m.deleted_at IS NULL) AS workspaces
FROM users u
WHERE u.deleted_at IS NULL;

CREATE OR REPLACE VIEW platform_members_v WITH (security_barrier = true) AS
SELECT m.org_id, m.user_id, m.role, u.email, u.name, m.created_at
FROM organization_members m
JOIN users u ON u.id = m.user_id
WHERE m.deleted_at IS NULL AND u.deleted_at IS NULL;

CREATE OR REPLACE VIEW platform_ledger_v WITH (security_barrier = true) AS
SELECT l.id, l.org_id, o.name AS org_name, l.kind, l.amount, l.provider, l.currency,
       l.charged_minor, l.reason, l.idempotency_key, l.created_at
FROM coin_ledger l
JOIN organizations o ON o.id = l.org_id;

CREATE OR REPLACE VIEW platform_connectors_v WITH (security_barrier = true) AS
SELECT c.id, c.org_id, o.name AS org_name, c.provider_name, c.name, c.state::text AS state, c.enabled,
       c.auth_backend, c.last_sync_at, c.sync_failures, c.created_at,
       h.last_success_sync, h.last_failed_sync
FROM connectors c
JOIN organizations o ON o.id = c.org_id
LEFT JOIN connector_health h ON h.connector_id = c.id
WHERE c.deleted_at IS NULL;

CREATE OR REPLACE VIEW platform_sync_jobs_v WITH (security_barrier = true) AS
SELECT j.id, j.org_id, j.connector_id, j.provider, j.state, j.items_processed, j.items_failed,
       j.attempts, j.max_attempts, j.error_message, j.triggered_by, j.created_at, j.started_at, j.finished_at
FROM sync_jobs j;

CREATE OR REPLACE VIEW platform_processing_v WITH (security_barrier = true) AS
SELECT p.id, p.org_id, p.status, p.attempts, p.max_attempts, p.error_message, p.created_at, p.updated_at
FROM processing_jobs p;

CREATE OR REPLACE VIEW platform_dlq_v WITH (security_barrier = true) AS
SELECT d.id, d.org_id, d.event_type, d.error_message, d.failed_at
FROM event_dlq d;

CREATE OR REPLACE VIEW platform_auth_events_v WITH (security_barrier = true) AS
SELECT a.id, a.user_id, a.email, a.event_type, a.ip_address, a.device_details, a.created_at
FROM authentication_events a;

CREATE OR REPLACE VIEW platform_usage_v WITH (security_barrier = true) AS
SELECT u.org_id, u.metric, u.quantity, u.created_at
FROM usage_events u;

CREATE OR REPLACE VIEW platform_webhooks_v WITH (security_barrier = true) AS
SELECT w.id, w.provider_name, w.processed, w.created_at
FROM webhook_events w;

CREATE OR REPLACE VIEW platform_exports_v WITH (security_barrier = true) AS
SELECT e.id, e.org_id, e.scope, e.status, e.item_count, e.bytes, e.error, e.attempts, e.created_at, e.finished_at
FROM export_jobs e;

-- ---------------------------------------------------------------------------
-- the role
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_platform') THEN
        -- No password here: an operator sets it (deploy.sh does). Until then the
        -- role cannot log in, and the portal reports itself as not configured.
        CREATE ROLE brainers_platform LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO brainers_platform;

GRANT SELECT ON
    platform_workspaces_v, platform_users_v, platform_members_v, platform_ledger_v, platform_connectors_v,
    platform_sync_jobs_v, platform_processing_v, platform_dlq_v, platform_auth_events_v,
    platform_usage_v, platform_webhooks_v, platform_exports_v
TO brainers_platform;

GRANT SELECT, INSERT, UPDATE, DELETE ON platform_admins, platform_admin_sessions, platform_admin_challenges TO brainers_platform;
GRANT SELECT, INSERT ON platform_admin_audit TO brainers_platform;
GRANT USAGE ON SEQUENCE platform_admin_audit_id_seq TO brainers_platform;
GRANT SELECT, UPDATE ON contact_messages TO brainers_platform;

-- the public contact form writes through the API's own role
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_app') THEN
        GRANT INSERT ON contact_messages TO brainers_app;
    END IF;
END
$$;
