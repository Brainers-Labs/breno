-- 045: LLM provider registry — custom-LLM integration.
--
-- Extends the per-org provider_settings with an encrypted API key and a
-- default-provider marker, and adds per-agent model routing so each agent role
-- can be pointed at a specific provider/model. Keys are AES-256-GCM encrypted
-- at rest (internal/security/crypto.go, CREDENTIAL_ENCRYPTION_KEY); the plaintext
-- never leaves the server and is redacted on every read.

ALTER TABLE provider_settings ADD COLUMN IF NOT EXISTS api_key_encrypted BYTEA;
ALTER TABLE provider_settings ADD COLUMN IF NOT EXISTS is_default BOOLEAN NOT NULL DEFAULT FALSE;

-- At most one default provider per org (soft-deletes excluded).
CREATE UNIQUE INDEX IF NOT EXISTS uniq_default_provider_per_org
    ON provider_settings (org_id)
    WHERE is_default AND deleted_at IS NULL;

-- Per-agent → provider/model routing. A missing binding falls back to the org
-- default provider, then to the env-configured provider.
CREATE TABLE IF NOT EXISTS agent_model_bindings (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    agent_name     VARCHAR(100) NOT NULL,
    provider_name  VARCHAR(100) NOT NULL,
    model_override VARCHAR(100),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT unique_org_agent UNIQUE (org_id, agent_name)
);

CREATE INDEX IF NOT EXISTS idx_agent_model_bindings_org ON agent_model_bindings (org_id);
