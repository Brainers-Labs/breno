-- 028: Usage metering (H5.4). Append-only per-org usage events that roll up
-- into billable/reportable quantities (queries, tokens, documents, seats).
-- The foundation for tenant billing and cost observability.

CREATE TABLE IF NOT EXISTS usage_events (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id     UUID        NOT NULL,
    metric     VARCHAR(64) NOT NULL, -- e.g. rag_query, llm_tokens, document_ingest
    quantity   BIGINT      NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Rollups query by org + metric over a time window; BRIN on the append-only
-- timestamp keeps the index tiny.
CREATE INDEX IF NOT EXISTS idx_usage_events_org_metric ON usage_events (org_id, metric);
CREATE INDEX IF NOT EXISTS idx_usage_events_created_brin ON usage_events USING brin (created_at);
