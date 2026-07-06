-- Create graph metrics cache table
CREATE TABLE IF NOT EXISTS graph_metrics (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        UUID NOT NULL,
    node_id       TEXT NOT NULL,
    pagerank      DOUBLE PRECISION DEFAULT 0.0,
    betweenness   DOUBLE PRECISION DEFAULT 0.0,
    community     BIGINT DEFAULT 0,
    degree        INTEGER DEFAULT 0,
    calculated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (org_id, node_id)
);

-- Create graph health scores history table
CREATE TABLE IF NOT EXISTS graph_health_scores (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL,
    knowledge_density   DOUBLE PRECISION DEFAULT 0.0,
    doc_coverage        DOUBLE PRECISION DEFAULT 0.0,
    freshness           DOUBLE PRECISION DEFAULT 0.0,
    decision_confidence DOUBLE PRECISION DEFAULT 0.0,
    compliance_rate     DOUBLE PRECISION DEFAULT 0.0,
    overall_score       DOUBLE PRECISION DEFAULT 0.0,
    calculated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
