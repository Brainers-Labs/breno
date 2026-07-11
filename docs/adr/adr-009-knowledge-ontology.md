# ADR-009: Knowledge Ontology v1 & Representation Rules

**Status:** Accepted (2026-07-12) · **Phase:** P2 (Gate G2) · **Supersedes:** none

## Context

Extraction, storage, and the graph each embedded their own implicit vocabulary.
This ADR makes the ontology explicit and binding: the extraction validator
(`internal/ai/schema`), the canonical entity layer (035), the temporal edge
model (036), and every visualizer must speak exactly this vocabulary.

## Decision 1 — Representation layers

| Layer | Store | Semantics |
|---|---|---|
| **Mention** | `ai_entities` / `ai_relationships` (Postgres) | one row per extraction occurrence; immutable; full provenance (doc, chunk, source quote, confidence) |
| **Identity** | `canonical_entities` + `entity_aliases` (Postgres) | one row per real-world thing per org; mentions point to it; ambiguity goes to `entity_merge_candidates`, never silent merges |
| **Graph** | Neo4j | projection of identities + relations for traversal; rebuildable from Postgres at any time — **Postgres is the source of truth**, Neo4j is a derived index |
| **Vectors** | `evidence_chunk_embeddings` | passage-level retrieval index; likewise derived, rebuildable |

## Decision 2 — Entity types (closed set + CUSTOM)

`PERSON, ORGANIZATION, PROJECT, DEPARTMENT, TEAM, POLICY, PRODUCT,
TECHNOLOGY, LOCATION, DOCUMENT, MEETING, EVENT, DATE, SKILL, CUSTOM`

- The set is **closed**: adding a type is an ADR-009 revision, because every
  type addition fans out to the validator, resolver scoping, and UI filters.
- `CUSTOM` is the escape hatch for genuinely unclassifiable things. If >15%
  of an org's canonicals are CUSTOM, the ontology is failing — measure this
  in graph health rather than silently absorbing drift.

## Decision 3 — Relationship vocabulary (directional)

`WORKS_ON, REPORTS_TO, OWNS, USES, DEPENDS_ON, RELATED_TO, CREATED,
REFERENCES, MENTIONS, APPROVED, SUPPORTS, BLOCKS, MEMBER_OF, LEADS,
ATTENDED, IMPLEMENTED_BY`

- Direction reads **subject → verb → object** (`PERSON WORKS_ON PROJECT`,
  `PROJECT DEPENDS_ON PROJECT`). Reversals are a validator error, not a
  second edge.
- `RELATED_TO` is the semantic fallback; like CUSTOM it is tolerated, watched,
  and a candidate for reclassification passes (P4 relationship discovery).

## Decision 4 — Time (temporal edges, 036)

- Every relationship carries `valid_from` (when the fact became known —
  extraction time unless a better source date exists) and `valid_to`
  (NULL while current).
- **Append-only lineage:** facts are never destructively updated. A changed
  fact closes the old edge (`valid_to`, `superseded_by` → new edge id) and
  writes a new one.
- Point-in-time reads filter `valid_from <= T AND (valid_to IS NULL OR
  valid_to > T)` — served by `GET /api/v1/graph/relationships/as-of`.

## Decision 5 — Confidence

Confidence semantics are defined in `docs/confidence-semantics.md` and apply
unchanged at every layer above; edges inherit mention confidence, identities
carry the max over their mentions.

## Consequences

- Extraction validator, resolver, and graph projection share one vocabulary;
  drift between them is a bug, not a style choice.
- Neo4j (and vectors) can be dropped and rebuilt from Postgres — disaster
  recovery and re-projection are the same operation.
- Ontology evolution is deliberate (ADR revision), keeping Gate G2's
  precision guarantees meaningful over time.
