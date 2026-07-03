-- Migration 006: AI Knowledge Extraction Tables
-- Stores entities, relationships, and analysis results from the AI Processing Pipeline (Phase 2.7)

-- Table: ai_entities
-- Stores structured entities extracted from documents by the LLM
CREATE TABLE IF NOT EXISTS ai_entities (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    doc_id           UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    job_id           UUID NOT NULL REFERENCES processing_jobs(id) ON DELETE CASCADE,
    entity_type      VARCHAR(100) NOT NULL,   -- PERSON, ORG, PROJECT, POLICY, TECHNOLOGY, etc.
    name             TEXT NOT NULL,
    description      TEXT,
    confidence_score DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    source_text      TEXT,                    -- verbatim supporting quote from source document
    chunk_id         VARCHAR(50),             -- which document chunk the entity was extracted from
    metadata         JSONB DEFAULT '{}',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Table: ai_relationships
-- Stores typed directed relationships between extracted entities
CREATE TABLE IF NOT EXISTS ai_relationships (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    doc_id           UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    job_id           UUID NOT NULL REFERENCES processing_jobs(id) ON DELETE CASCADE,
    from_entity_id   UUID NOT NULL REFERENCES ai_entities(id) ON DELETE CASCADE,
    to_entity_id     UUID NOT NULL REFERENCES ai_entities(id) ON DELETE CASCADE,
    relation_type    VARCHAR(100) NOT NULL,   -- WORKS_ON, REPORTS_TO, OWNS, USES, DEPENDS_ON, etc.
    confidence_score DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    source_text      TEXT,
    chunk_id         VARCHAR(50),
    metadata         JSONB DEFAULT '{}',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Table: ai_analysis_results
-- Stores per-document AI processing summary and aggregate statistics
CREATE TABLE IF NOT EXISTS ai_analysis_results (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    doc_id              UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE UNIQUE,
    job_id              UUID NOT NULL REFERENCES processing_jobs(id) ON DELETE CASCADE,
    summary             TEXT,
    entity_count        INT NOT NULL DEFAULT 0,
    relationship_count  INT NOT NULL DEFAULT 0,
    evidence_count      INT NOT NULL DEFAULT 0,
    confidence_score    DOUBLE PRECISION,
    model_provider      VARCHAR(100),
    prompt_version      VARCHAR(50),
    tokens_used         INT,
    processing_ms       BIGINT,
    raw_output          JSONB,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for fast lookups
CREATE INDEX IF NOT EXISTS idx_ai_entities_doc_id      ON ai_entities(doc_id);
CREATE INDEX IF NOT EXISTS idx_ai_entities_job_id      ON ai_entities(job_id);
CREATE INDEX IF NOT EXISTS idx_ai_entities_type        ON ai_entities(entity_type);
CREATE INDEX IF NOT EXISTS idx_ai_relationships_doc_id ON ai_relationships(doc_id);
CREATE INDEX IF NOT EXISTS idx_ai_relationships_from   ON ai_relationships(from_entity_id);
CREATE INDEX IF NOT EXISTS idx_ai_relationships_to     ON ai_relationships(to_entity_id);
CREATE INDEX IF NOT EXISTS idx_ai_analysis_doc_id      ON ai_analysis_results(doc_id);

-- Add retry_count to processing_jobs for retry tracking
ALTER TABLE processing_jobs ADD COLUMN IF NOT EXISTS retry_count INT NOT NULL DEFAULT 0;
