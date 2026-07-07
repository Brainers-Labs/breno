-- 026: pgvector for approximate-nearest-neighbour semantic search.
-- Similarity previously ran a hand-written cosine_similarity(float8[],
-- float8[]) SQL function over every embedding — a linear scan per query
-- (audit PF-2). pgvector's HNSW index makes it sublinear.
--
-- Requires the pgvector/pgvector:pgNN image (docker-compose + CI switched to
-- it). The extension is a superset of stock Postgres, so all prior
-- migrations still apply.

CREATE EXTENSION IF NOT EXISTS vector;

-- Typed vector column alongside the legacy float8[] (kept so old rows and the
-- fallback path keep working). 1024 = the standardized embedding dimension
-- (apps/api/internal/infrastructure/search/dimensions.go).
ALTER TABLE evidence_embeddings
    ADD COLUMN IF NOT EXISTS embedding_vec vector(1024);

-- Backfill existing rows whose float8[] length matches the fixed dimension.
UPDATE evidence_embeddings
SET embedding_vec = embedding::text::vector
WHERE embedding_vec IS NULL
  AND array_length(embedding, 1) = 1024;

-- HNSW index for cosine distance (<=> operator). m/ef_construction are
-- pgvector defaults tuned for recall/build-time balance.
CREATE INDEX IF NOT EXISTS idx_evidence_embeddings_hnsw
    ON evidence_embeddings USING hnsw (embedding_vec vector_cosine_ops);
