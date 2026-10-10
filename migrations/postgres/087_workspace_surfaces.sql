-- 087: workspace surfaces added with the Agents-first web app.
--
--   1. super_admin role  — between owner and admin; appointed by the owner
--   2. security          — retention + legal hold, MFA enforcement, MFA
--                          (TOTP) enrollment, workspace deletion schedule
--   3. artifacts         — pages/reports/dashboards agents publish; private
--                          until shared through an unguessable link
--   4. brand_profiles    — what agents need to stay on brand
--   5. business_brains   — external OpenAI-compatible experts agents consult
--   6. ai_accounts       — bring-your-own model keys, tried in order before
--                          workspace credits
--   7. billing_settings  — auto top-up
--   8. requests          — white-label applications, integration requests
--   9. skills            — SKILL.md bodies, categories, library provenance
--  10. agents            — avatar and visibility

-- ── 1. Roles ────────────────────────────────────────────────────────────────
ALTER TABLE organization_members DROP CONSTRAINT IF EXISTS chk_member_role;
ALTER TABLE organization_members ADD CONSTRAINT chk_member_role
    CHECK (role IN ('owner', 'super_admin', 'admin', 'member', 'viewer'));

-- ── 2. Security ─────────────────────────────────────────────────────────────
-- 0 = keep forever. Legal hold pauses every retention deletion.
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS retention_days INTEGER NOT NULL DEFAULT 0;
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS legal_hold BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS require_mfa BOOLEAN NOT NULL DEFAULT FALSE;
-- A scheduled deletion: access stops immediately, data is erased after the
-- grace period unless the owner restores the workspace first.
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS deletion_scheduled_for TIMESTAMPTZ;
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS deletion_requested_by UUID REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE organizations DROP CONSTRAINT IF EXISTS chk_org_retention;
ALTER TABLE organizations ADD CONSTRAINT chk_org_retention CHECK (retention_days >= 0 AND retention_days <= 3650);

-- TOTP: the confirmed secret, a pending one during enrollment, and hashed
-- one-time recovery codes. Secrets are encrypted with the credential cipher.
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_secret_enc BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_pending_secret_enc BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_recovery_hashes TEXT[] NOT NULL DEFAULT '{}';

-- A password sign-in for an MFA-enrolled user stops here until the code is
-- verified. token_hash is sha256 of the challenge token handed to the client.
CREATE TABLE IF NOT EXISTS mfa_challenges (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash TEXT NOT NULL UNIQUE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    org_id     UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    role       TEXT NOT NULL,
    device     TEXT NOT NULL DEFAULT '',
    browser    TEXT NOT NULL DEFAULT '',
    os         TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    country    TEXT NOT NULL DEFAULT '',
    attempts   INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_mfa_challenges_expiry ON mfa_challenges (expires_at);

-- Sessions are listed per workspace member; index the lookups.
CREATE INDEX IF NOT EXISTS idx_sessions_user_active ON sessions (user_id, last_activity DESC) WHERE revoked_at IS NULL;

-- ── 3. Artifacts ────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS artifacts (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    title               TEXT NOT NULL,
    kind                TEXT NOT NULL DEFAULT 'page',
    description         TEXT NOT NULL DEFAULT '',
    content_html        TEXT NOT NULL,
    created_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    agent_definition_id UUID REFERENCES agent_definitions(id) ON DELETE SET NULL,
    task_id             UUID,
    -- NULL while private; set when someone shares it.
    share_token         TEXT UNIQUE,
    shared_at           TIMESTAMPTZ,
    shared_by           UUID REFERENCES users(id) ON DELETE SET NULL,
    view_count          INTEGER NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_artifact_kind CHECK (kind IN ('page', 'report', 'dashboard')),
    CONSTRAINT chk_artifact_size CHECK (octet_length(content_html) <= 2097152)
);
CREATE INDEX IF NOT EXISTS idx_artifacts_org ON artifacts (org_id, created_at DESC);

-- Public share links resolve here first (no tenant yet), then the artifact is
-- read scoped to its workspace. Not row-level secured on purpose: the token
-- is the access control, and only token → workspace is exposed.
CREATE TABLE IF NOT EXISTS artifact_share_links (
    token       TEXT PRIMARY KEY,
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    artifact_id UUID NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_artifact_share_link ON artifact_share_links (artifact_id);

-- ── 4. Brand profiles ───────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS brand_profiles (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    website_url   TEXT NOT NULL DEFAULT '',
    logo_url      TEXT NOT NULL DEFAULT '',
    colors        TEXT[] NOT NULL DEFAULT '{}',
    fonts         TEXT[] NOT NULL DEFAULT '{}',
    tagline       TEXT NOT NULL DEFAULT '',
    business      TEXT NOT NULL DEFAULT '',
    audience      TEXT NOT NULL DEFAULT '',
    voice         TEXT NOT NULL DEFAULT '',
    offerings     TEXT NOT NULL DEFAULT '',
    pricing       TEXT NOT NULL DEFAULT '',
    dos           TEXT[] NOT NULL DEFAULT '{}',
    donts         TEXT[] NOT NULL DEFAULT '{}',
    -- manual | extracted
    source        TEXT NOT NULL DEFAULT 'manual',
    is_default    BOOLEAN NOT NULL DEFAULT FALSE,
    created_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_brand_source CHECK (source IN ('manual', 'extracted'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_brand_default ON brand_profiles (org_id) WHERE is_default;

-- ── 5. Business brains ──────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS business_brains (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    base_url       TEXT NOT NULL,
    model_id       TEXT NOT NULL,
    api_key_enc    BYTEA NOT NULL,
    -- Agents allowed to consult it (empty = none yet).
    agent_ids      UUID[] NOT NULL DEFAULT '{}',
    status         TEXT NOT NULL DEFAULT 'ok',
    last_tested_at TIMESTAMPTZ,
    last_error     TEXT NOT NULL DEFAULT '',
    created_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_brain_status CHECK (status IN ('ok', 'failing'))
);
CREATE INDEX IF NOT EXISTS idx_business_brains_org ON business_brains (org_id);

-- ── 6. Your AI accounts ─────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS ai_accounts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- anthropic | openai | openai_compatible
    provider    TEXT NOT NULL,
    label       TEXT NOT NULL,
    base_url    TEXT NOT NULL DEFAULT '',
    model       TEXT NOT NULL DEFAULT '',
    api_key_enc BYTEA NOT NULL,
    key_hint    TEXT NOT NULL DEFAULT '',
    position    INTEGER NOT NULL,
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    last_used_at   TIMESTAMPTZ,
    last_error     TEXT NOT NULL DEFAULT '',
    last_error_at  TIMESTAMPTZ,
    created_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_ai_account_provider CHECK (provider IN ('anthropic', 'openai', 'openai_compatible'))
);
CREATE INDEX IF NOT EXISTS idx_ai_accounts_order ON ai_accounts (org_id, position);

-- ── 7. Billing settings ─────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS billing_settings (
    org_id                   UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    auto_topup_enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    auto_topup_threshold     BIGINT NOT NULL DEFAULT 100,
    auto_topup_pack_id       TEXT NOT NULL DEFAULT 'usd-20',
    stripe_customer_id       TEXT NOT NULL DEFAULT '',
    stripe_payment_method_id TEXT NOT NULL DEFAULT '',
    card_label               TEXT NOT NULL DEFAULT '',
    last_auto_topup_at       TIMESTAMPTZ,
    last_auto_topup_error    TEXT NOT NULL DEFAULT '',
    billing_email            TEXT NOT NULL DEFAULT '',
    billing_name             TEXT NOT NULL DEFAULT '',
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_auto_topup_threshold CHECK (auto_topup_threshold >= 0)
);

-- ── 8. Requests ─────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS white_label_applications (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    submitted_by     UUID REFERENCES users(id) ON DELETE SET NULL,
    company_name     TEXT NOT NULL,
    website          TEXT NOT NULL DEFAULT '',
    contact_name     TEXT NOT NULL,
    contact_email    TEXT NOT NULL,
    expected_clients TEXT NOT NULL DEFAULT '',
    use_case         TEXT NOT NULL,
    custom_domain    TEXT NOT NULL DEFAULT '',
    -- submitted → reviewing → approved | declined (moved by Breno staff)
    status           TEXT NOT NULL DEFAULT 'submitted',
    review_note      TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_white_label_status CHECK (status IN ('submitted', 'reviewing', 'approved', 'declined'))
);
CREATE INDEX IF NOT EXISTS idx_white_label_org ON white_label_applications (org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS integration_requests (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    requested_by UUID REFERENCES users(id) ON DELETE SET NULL,
    app_name     TEXT NOT NULL,
    app_url      TEXT NOT NULL DEFAULT '',
    use_case     TEXT NOT NULL DEFAULT '',
    provider_key TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'open',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_integration_request_status CHECK (status IN ('open', 'planned', 'done', 'declined'))
);
CREATE INDEX IF NOT EXISTS idx_integration_requests_org ON integration_requests (org_id, created_at DESC);

-- ── 9. Skills: SKILL.md ─────────────────────────────────────────────────────
ALTER TABLE skills ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT '';
ALTER TABLE skills ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
-- The library entry a skill was installed from ('' for custom skills).
ALTER TABLE skills ADD COLUMN IF NOT EXISTS library_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS uq_skills_library ON skills (org_id, library_key) WHERE library_key <> '' AND status = 'active';
-- A version written as SKILL.md markdown instead of structured steps.
ALTER TABLE skill_versions ADD COLUMN IF NOT EXISTS body_md TEXT NOT NULL DEFAULT '';
ALTER TABLE skill_versions DROP CONSTRAINT IF EXISTS chk_skill_version_source;
ALTER TABLE skill_versions ADD CONSTRAINT chk_skill_version_source
    CHECK (source IN ('manual', 'teach', 'revert', 'library', 'upload'));

-- ── 10. Agents ──────────────────────────────────────────────────────────────
-- One-time routines run at their next slot, then pause themselves.
ALTER TABLE routines ADD COLUMN IF NOT EXISTS run_once BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE agent_definitions ADD COLUMN IF NOT EXISTS avatar TEXT NOT NULL DEFAULT '';
-- private: only its owner (and workspace managers) see and run it.
ALTER TABLE agent_definitions ADD COLUMN IF NOT EXISTS visibility TEXT NOT NULL DEFAULT 'workspace';
ALTER TABLE agent_definitions DROP CONSTRAINT IF EXISTS chk_agent_visibility;
ALTER TABLE agent_definitions ADD CONSTRAINT chk_agent_visibility CHECK (visibility IN ('private', 'workspace'));

-- ── Tenant isolation (same mechanism as 023/076/078/081/082) ───────────────
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['artifacts', 'brand_profiles', 'business_brains', 'ai_accounts',
                             'billing_settings', 'white_label_applications', 'integration_requests']
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_isolation', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid) WITH CHECK (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid)', t || '_tenant_isolation', t);
    END LOOP;
END $$;
