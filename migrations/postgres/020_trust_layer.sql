-- ==============================================================================
-- Company Brain MVP — Migration 017: Platform Trust Layer & AI Observability
-- ==============================================================================

CREATE TABLE IF NOT EXISTS source_authority (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type TEXT NOT NULL UNIQUE,
    authority_score FLOAT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed defaults
INSERT INTO source_authority (source_type, authority_score) VALUES
('slack', 0.45),
('pdf', 0.98),
('memo', 1.00),
('web', 0.50),
('database', 0.90)
ON CONFLICT (source_type) DO UPDATE SET authority_score = EXCLUDED.authority_score;

CREATE TABLE IF NOT EXISTS trust_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_id TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    semantic_confidence FLOAT NOT NULL DEFAULT 1.0,
    retrieval_confidence FLOAT NOT NULL DEFAULT 1.0,
    grounding_score FLOAT NOT NULL DEFAULT 1.0,
    freshness_score FLOAT NOT NULL DEFAULT 1.0,
    authority_score FLOAT NOT NULL DEFAULT 1.0,
    consensus_score FLOAT NOT NULL DEFAULT 1.0,
    reasoning_confidence FLOAT NOT NULL DEFAULT 1.0,
    overall_trust FLOAT NOT NULL DEFAULT 1.0,
    last_verified TIMESTAMPTZ,
    last_seen TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_modified TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    verification_due TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_trust_scores_entity ON trust_scores(entity_id, entity_type);

CREATE TABLE IF NOT EXISTS grounding_audits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    history_id UUID NOT NULL,
    statement TEXT NOT NULL,
    grounding_status TEXT NOT NULL,
    source_chunk_ids TEXT[] DEFAULT '{}',
    audit_notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS search_provenance (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    history_id UUID NOT NULL,
    chunk_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    is_cited BOOLEAN NOT NULL DEFAULT FALSE,
    attributions JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS entity_provenance (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_id TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    upstream_id TEXT NOT NULL,
    upstream_type TEXT NOT NULL,
    relation_type TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS reasoning_traces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    history_id UUID NOT NULL,
    step_name TEXT NOT NULL,
    step_description TEXT,
    input_payload JSONB DEFAULT '{}',
    output_payload JSONB DEFAULT '{}',
    confidence_bounds FLOAT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS knowledge_conflicts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_id TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    property_name TEXT NOT NULL,
    val_a TEXT NOT NULL,
    source_a_id TEXT NOT NULL,
    source_a_type TEXT NOT NULL,
    val_b TEXT NOT NULL,
    source_b_id TEXT NOT NULL,
    source_b_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending_review',
    resolution_notes TEXT,
    resolved_by TEXT,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS trust_alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    alert_type TEXT NOT NULL,
    severity TEXT NOT NULL,
    message TEXT NOT NULL,
    entity_id TEXT,
    entity_type TEXT,
    metadata JSONB DEFAULT '{}',
    resolved BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS hallucination_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    history_id UUID NOT NULL,
    grounding_score FLOAT NOT NULL,
    raw_answer TEXT NOT NULL,
    corrected_answer TEXT,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ai_metrics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    history_id UUID NOT NULL,
    model TEXT NOT NULL,
    latency_ms INT NOT NULL,
    prompt_tokens INT NOT NULL,
    completion_tokens INT NOT NULL,
    cache_hit_ratio FLOAT NOT NULL DEFAULT 0.0,
    retrieval_latency_ms INT NOT NULL DEFAULT 0,
    graph_latency_ms INT NOT NULL DEFAULT 0,
    reasoning_latency_ms INT NOT NULL DEFAULT 0,
    workflow_duration_ms INT NOT NULL DEFAULT 0,
    connector_latency_ms INT NOT NULL DEFAULT 0,
    memory_retrieval_time_ms INT NOT NULL DEFAULT 0,
    hallucination_rate FLOAT NOT NULL DEFAULT 0.0,
    retry_count INT NOT NULL DEFAULT 0,
    fallback_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS evidence_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_id TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    evidence_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type TEXT NOT NULL,
    actor TEXT NOT NULL,
    details JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
