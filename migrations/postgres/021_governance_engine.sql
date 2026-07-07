CREATE TABLE IF NOT EXISTS compliance_policies (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    name            TEXT NOT NULL,
    version         TEXT NOT NULL,
    status          TEXT NOT NULL, -- 'Published' | 'Deprecated' | 'Archived'
    policy_type     TEXT NOT NULL, -- 'GDPR' | 'NDPA' | 'HIPAA' | 'AI'
    risk_threshold  INT NOT NULL DEFAULT 50,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS policy_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    policy_id       UUID NOT NULL REFERENCES compliance_policies(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    condition_json  JSONB NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS compliance_audits (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    user_id         UUID NOT NULL,
    action          TEXT NOT NULL,
    risk_score      INT NOT NULL,
    decision        TEXT NOT NULL, -- 'Permit' | 'Deny' | 'Redact'
    explanation     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS policy_violations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    audit_id        UUID NOT NULL REFERENCES compliance_audits(id) ON DELETE CASCADE,
    org_id          UUID NOT NULL,
    details         JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
