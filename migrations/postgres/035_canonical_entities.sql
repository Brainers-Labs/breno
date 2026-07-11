-- 035: Canonical entity layer (P2.2 — entity resolution v2).
-- ai_entities is the MENTION table: one row per extraction occurrence, with
-- provenance (doc, chunk, job). Measured live: 644 mentions → 427 distinct
-- normalized names (34% duplicates; "Go" ×19, "Neo4j" ×18), plus alias-level
-- splits normalization can't catch ("postgres" vs "postgresql").
-- This migration adds the identity layer above mentions:
--   canonical_entities      — one row per real-world thing (org+type+name)
--   entity_aliases          — alternative surface forms that resolve to it
--   entity_merge_candidates — near-duplicates awaiting human confirmation
-- Mentions gain canonical_id but are never destructively merged (immutable
-- lineage: every extraction keeps its provenance).

CREATE TABLE IF NOT EXISTS canonical_entities (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL,
    entity_type     VARCHAR(100) NOT NULL,
    canonical_name  TEXT NOT NULL,          -- display form (first/best seen)
    normalized_name TEXT NOT NULL,          -- lower/trimmed/collapsed key
    description     TEXT,
    mention_count   INT NOT NULL DEFAULT 1,
    confidence      DOUBLE PRECISION NOT NULL DEFAULT 0,
    first_seen      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, entity_type, normalized_name)
);

CREATE INDEX IF NOT EXISTS idx_canonical_entities_org_type
    ON canonical_entities (org_id, entity_type);

-- Trigram index so near-duplicate detection (similarity()) is indexed.
CREATE INDEX IF NOT EXISTS idx_canonical_entities_name_trgm
    ON canonical_entities USING gin (normalized_name gin_trgm_ops);

CREATE TABLE IF NOT EXISTS entity_aliases (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical_id     UUID NOT NULL REFERENCES canonical_entities(id) ON DELETE CASCADE,
    alias            TEXT NOT NULL,
    normalized_alias TEXT NOT NULL,
    source           VARCHAR(50) NOT NULL DEFAULT 'auto', -- auto | human | seed
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (canonical_id, normalized_alias)
);

CREATE INDEX IF NOT EXISTS idx_entity_aliases_norm
    ON entity_aliases (normalized_alias);

CREATE TABLE IF NOT EXISTS entity_merge_candidates (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL,
    canonical_a  UUID NOT NULL REFERENCES canonical_entities(id) ON DELETE CASCADE,
    canonical_b  UUID NOT NULL REFERENCES canonical_entities(id) ON DELETE CASCADE,
    similarity   DOUBLE PRECISION NOT NULL,
    method       VARCHAR(50) NOT NULL DEFAULT 'trigram', -- trigram | embedding
    status       VARCHAR(20) NOT NULL DEFAULT 'pending', -- pending | approved | rejected
    decided_by   UUID,
    decided_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (canonical_a, canonical_b)
);

CREATE INDEX IF NOT EXISTS idx_merge_candidates_pending
    ON entity_merge_candidates (org_id, created_at)
    WHERE status = 'pending';

-- Mentions link to their canonical identity; nullable so historical rows are
-- valid until backfilled, and mention provenance is never destroyed.
ALTER TABLE ai_entities ADD COLUMN IF NOT EXISTS canonical_id UUID REFERENCES canonical_entities(id);
CREATE INDEX IF NOT EXISTS idx_ai_entities_canonical ON ai_entities (canonical_id);
