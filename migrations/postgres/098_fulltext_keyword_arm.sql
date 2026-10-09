-- 098: the keyword arm becomes a real full-text arm (Phase 8A).
--
-- It was `ILIKE '%<the whole question>%'` with a flat 0.80 score, so it only
-- ever matched when the user's exact sentence appeared in the text, and every
-- match it did find ranked identically — leaving the fusion step nothing to
-- weigh. This migration gives Postgres the indexes to do the job properly.
--
-- The indexed unit is the chunk, because that is what the semantic arm reads
-- (034's evidence_chunk_embeddings.chunk_text). Indexing a different unit —
-- whole evidence rows — would make one passage appear twice in the fused
-- result at two granularities, and the rank of the two would disagree.
--
-- 'simple' rather than 'english': this is a multilingual product, and 'simple'
-- only lowercases and splits. A per-language configuration would stem better
-- for English queries and worse for every other language, and the language of
-- a document is not recorded anywhere to pick one per row. Where stemming
-- would have helped, the trigram arm below covers it.
--
-- The configuration must be a literal for the expression to be immutable,
-- which is what a generated column requires; 'simple' as a bare regconfig
-- name is a constant, not a session setting.

-- The chunk text the semantic arm already reads.
ALTER TABLE evidence_chunk_embeddings
    ADD COLUMN IF NOT EXISTS chunk_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', chunk_text)) STORED;

CREATE INDEX IF NOT EXISTS idx_chunk_embeddings_tsv
    ON evidence_chunk_embeddings USING gin (chunk_tsv);

-- Identifier lookup: `zebra-123`, `INC-4471`, `v2.1.0`. websearch_to_tsquery
-- splits those into separate lexemes, and 'simple' does not stem them back
-- together, so a search for the id as written finds nothing in the tsvector.
-- A trigram index answers the substring match that does work, and the arm
-- asks for it only when the query actually contains an identifier-shaped
-- token, so ordinary prose pays nothing for it.
CREATE INDEX IF NOT EXISTS idx_chunk_embeddings_text_trgm
    ON evidence_chunk_embeddings USING gin (chunk_text gin_trgm_ops);

-- Not every evidence row has chunks: chunking happens when the row is
-- indexed, and an unindexed row (no embedding provider configured, ingestion
-- failed part-way) still has its text and must still be findable. This is the
-- fallback arm's index — the same shape, one level up.
ALTER TABLE evidence
    ADD COLUMN IF NOT EXISTS text_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', extracted_text)) STORED;

CREATE INDEX IF NOT EXISTS idx_evidence_text_tsv
    ON evidence USING gin (text_tsv);

-- Titles are the thing people search for most confidently ("the Q3 planning
-- doc"), and they are short enough that a stemmed lexeme barely helps. A
-- title match contributes to the score rather than replacing a body match.
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS title_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', title)) STORED;

CREATE INDEX IF NOT EXISTS idx_documents_title_tsv
    ON documents USING gin (title_tsv);
