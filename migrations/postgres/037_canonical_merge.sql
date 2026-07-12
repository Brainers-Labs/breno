-- 037: Canonical merges are soft (P2.2 continued).
-- Approving a merge candidate never deletes the losing canonical: it is
-- marked merged_into the survivor, its mentions are repointed, and its name
-- becomes an alias of the survivor. Lineage stays reconstructible (ADR-009
-- append-only principle), and an erroneous merge can be unwound.

ALTER TABLE canonical_entities
    ADD COLUMN IF NOT EXISTS merged_into UUID REFERENCES canonical_entities(id);

CREATE INDEX IF NOT EXISTS idx_canonical_entities_merged
    ON canonical_entities (merged_into)
    WHERE merged_into IS NOT NULL;
