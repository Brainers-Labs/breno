-- 036: Temporal edges (P2.3) — time as a first-class property of knowledge.
-- Every relationship carries a validity interval:
--   valid_from     — when the fact became known (backfilled to extraction time)
--   valid_to       — NULL while current; set when superseded/invalidated
--   superseded_by  — the newer edge that replaced it (append-only lineage:
--                    edges are never destructively updated, per ADR-009)
-- Point-in-time queries ("what did we know at T?") filter
--   valid_from <= T AND (valid_to IS NULL OR valid_to > T).

ALTER TABLE ai_relationships
    ADD COLUMN IF NOT EXISTS valid_from TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS valid_to TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS superseded_by UUID REFERENCES ai_relationships(id);

-- A fact cannot be known before it was extracted.
UPDATE ai_relationships SET valid_from = created_at WHERE valid_from IS NULL;

ALTER TABLE ai_relationships
    ALTER COLUMN valid_from SET DEFAULT CURRENT_TIMESTAMP,
    ALTER COLUMN valid_from SET NOT NULL;

-- Point-in-time scans: open (current) edges are the hot set.
CREATE INDEX IF NOT EXISTS idx_ai_relationships_valid
    ON ai_relationships (valid_from)
    WHERE valid_to IS NULL;
