-- 039: Semantic memory recall (P4.6 / P3 carry-over).
-- memory_records recall was substring-only: "K8s rollout" could never recall
-- a memory about "Kubernetes deployment". Values gain an embedding so the
-- orchestrator can recall by meaning; the substring path remains as fallback.

ALTER TABLE memory_records
    ADD COLUMN IF NOT EXISTS value_embedding vector(1024);

CREATE INDEX IF NOT EXISTS idx_memory_records_embedding
    ON memory_records
    USING hnsw (value_embedding vector_cosine_ops)
    WHERE value_embedding IS NOT NULL;
