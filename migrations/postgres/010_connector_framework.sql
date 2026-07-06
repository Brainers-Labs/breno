-- Migration: 010_connector_framework.sql
-- Bounded context setup for Connector, SyncJob, Credentials, Webhooks and Checkpoints.

CREATE TYPE connector_state AS ENUM (
    'Disconnected',
    'Connecting',
    'Authenticating',
    'Connected',
    'Syncing',
    'Healthy',
    'RateLimited',
    'Expired',
    'Error',
    'Disabled'
);

CREATE TYPE sync_job_state AS ENUM (
    'Pending',
    'Queued',
    'Running',
    'Retrying',
    'Completed',
    'Cancelled',
    'Failed',
    'TimedOut'
);

CREATE TABLE connectors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    provider_name VARCHAR(100) NOT NULL,
    state connector_state NOT NULL DEFAULT 'Disconnected',
    sync_policy VARCHAR(50) NOT NULL DEFAULT 'ManualOnly',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    created_by UUID,
    updated_by UUID,
    deleted_at TIMESTAMP WITH TIME ZONE
);

CREATE TABLE connector_credentials (
    connector_id UUID PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    auth_type VARCHAR(50) NOT NULL,
    encrypted_payload BYTEA NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE connector_configurations (
    connector_id UUID PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE sync_checkpoints (
    connector_id UUID NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    object_type VARCHAR(100) NOT NULL,
    checkpoint_value VARCHAR(255) NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    PRIMARY KEY (connector_id, object_type)
);

CREATE TABLE sync_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    connector_id UUID NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    org_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    state sync_job_state NOT NULL DEFAULT 'Pending',
    items_processed INT NOT NULL DEFAULT 0,
    items_failed INT NOT NULL DEFAULT 0,
    bytes_downloaded BIGINT NOT NULL DEFAULT 0,
    api_calls_count INT NOT NULL DEFAULT 0,
    error_message TEXT,
    retry_count INT NOT NULL DEFAULT 0,
    started_at TIMESTAMP WITH TIME ZONE,
    finished_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE sync_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID REFERENCES sync_jobs(id) ON DELETE CASCADE,
    connector_id UUID NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    log_level VARCHAR(20) NOT NULL,
    message TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE webhook_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_name VARCHAR(100) NOT NULL,
    external_event_id VARCHAR(255) NOT NULL,
    idempotency_key VARCHAR(255) UNIQUE NOT NULL,
    processed BOOLEAN NOT NULL DEFAULT FALSE,
    payload JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE connector_metrics (
    connector_id UUID PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
    total_objects_synced BIGINT NOT NULL DEFAULT 0,
    total_objects_failed BIGINT NOT NULL DEFAULT 0,
    total_bytes_downloaded BIGINT NOT NULL DEFAULT 0,
    total_api_calls BIGINT NOT NULL DEFAULT 0,
    last_success_duration_ms INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE connector_health (
    connector_id UUID PRIMARY KEY REFERENCES connectors(id) ON DELETE CASCADE,
    last_success_sync TIMESTAMP WITH TIME ZONE,
    last_failed_sync TIMESTAMP WITH TIME ZONE,
    average_duration_ms INT NOT NULL DEFAULT 0,
    rate_limit_remaining INT,
    rate_limit_reset TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_connectors_org ON connectors(org_id);
CREATE INDEX idx_sync_jobs_connector ON sync_jobs(connector_id);
CREATE INDEX idx_webhook_events_idempotency ON webhook_events(idempotency_key);
