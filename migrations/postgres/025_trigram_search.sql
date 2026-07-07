-- 025: Trigram indexes for the keyword retrieval path.
-- Keyword search uses ILIKE '%term%', which cannot use a btree index and
-- forces a sequential scan over all evidence text (audit PF-2). pg_trgm GIN
-- indexes make substring ILIKE indexable.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Evidence body — the primary keyword target.
CREATE INDEX IF NOT EXISTS idx_evidence_text_trgm
    ON evidence USING gin (extracted_text gin_trgm_ops);

-- Document title — the secondary keyword target.
CREATE INDEX IF NOT EXISTS idx_documents_title_trgm
    ON documents USING gin (title gin_trgm_ops);
