-- ==============================================================================
-- Company Brain MVP — Migration 007: Semantic Search & RAG History Schema
-- ==============================================================================

-- 1. Create a native PL/pgSQL function to calculate cosine similarity on float8 arrays
CREATE OR REPLACE FUNCTION cosine_similarity(a float8[], b float8[])
RETURNS float8 AS $$
DECLARE
    dot_product float8 := 0;
    norm_a float8 := 0;
    norm_b float8 := 0;
    i int;
    dim_a int;
    dim_b int;
BEGIN
    dim_a := array_length(a, 1);
    dim_b := array_length(b, 1);
    
    IF dim_a IS NULL OR dim_b IS NULL OR dim_a <> dim_b THEN
        RETURN 0;
    END IF;
    
    FOR i IN 1..dim_a LOOP
        dot_product := dot_product + (a[i] * b[i]);
        norm_a := norm_a + (a[i] * a[i]);
        norm_b := norm_b + (b[i] * b[i]);
    END LOOP;
    
    IF norm_a = 0 OR norm_b = 0 THEN
        RETURN 0;
    END IF;
    
    RETURN dot_product / (sqrt(norm_a) * sqrt(norm_b));
END;
$$ LANGUAGE plpgsql;

-- 2. Create the evidence embeddings table carrying stable version mappings
CREATE TABLE IF NOT EXISTS evidence_embeddings (
    evidence_id UUID PRIMARY KEY REFERENCES evidence(id) ON DELETE CASCADE,
    embedding float8[] NOT NULL,
    model_name VARCHAR(100) NOT NULL,
    model_version VARCHAR(50) NOT NULL,
    dimensions INT NOT NULL,
    processing_run_id UUID NOT NULL,
    document_version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Create the Search & RAG Analytics History Table
CREATE TABLE IF NOT EXISTS search_history (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    question TEXT NOT NULL,
    answer TEXT,
    confidence FLOAT,
    search_mode VARCHAR(50) NOT NULL,
    prompt_version VARCHAR(50) NOT NULL,
    model_version VARCHAR(50) NOT NULL,
    retrieval_version VARCHAR(50) NOT NULL,
    processing_time_ms INT NOT NULL,
    retrieved_chunk_count INT NOT NULL,
    retrieved_entity_count INT NOT NULL,
    retrieved_docs UUID[],
    retrieved_entities TEXT[],
    feedback VARCHAR(50), -- e.g., 'thumb_up', 'thumb_down'
    tokens_used INT DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index search history for latency and timestamp filters
CREATE INDEX IF NOT EXISTS idx_search_history_created_at ON search_history(created_at);
