-- 034: Chunk-level embeddings.
-- evidence_embeddings stores ONE vector per evidence row (whole document).
-- Two failure modes surfaced live (P1): documents larger than the embedding
-- model's 8K-token input cap cannot be embedded at all, and whole-document
-- vectors blur fine-grained questions across the corpus (retrieval baseline:
-- hit@1 11%). Chunk-level vectors fix both: every chunk fits the model cap,
-- and retrieval returns the specific passage instead of the whole document.
-- chunk_text is stored so retrieval is self-contained regardless of future
-- chunker changes.

CREATE TABLE IF NOT EXISTS evidence_chunk_embeddings (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    evidence_id   UUID NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    chunk_index   INT  NOT NULL,
    chunk_text    TEXT NOT NULL,
    embedding_vec vector(1024),
    model_name    VARCHAR(100) NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (evidence_id, chunk_index)
);

-- ANN index for cosine similarity (same pattern as evidence_embeddings/024-era
-- HNSW). Partial: only rows with a vector participate.
CREATE INDEX IF NOT EXISTS idx_chunk_embeddings_hnsw
    ON evidence_chunk_embeddings
    USING hnsw (embedding_vec vector_cosine_ops)
    WHERE embedding_vec IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_chunk_embeddings_evidence
    ON evidence_chunk_embeddings (evidence_id);
