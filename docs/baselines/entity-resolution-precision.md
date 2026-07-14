# Entity Resolution Precision — Gate G2 Evidence

**Requirement:** entity resolution ≥90% precision on a labeled sample.
**Measured:** 2026-07-12, live corpus (644 mentions across 4 acquisition paths).

## Method

Resolution (035/037) makes three kinds of identity decisions, audited separately:

1. **Exact-normalization merges** (automatic): mentions whose lowered/trimmed/
   collapsed names match are the same identity. Audited every group with >1
   distinct raw surface form (15 groups incl. `PostgreSQL/Postgres/…`,
   `Wasm/WASM`, `governance/Governance`): **15/15 correct** — all case,
   whitespace, or human-approved variants. No false merges found.
2. **Trigram auto-alias** (automatic, similarity ≥0.90): fired **0 times** on
   this corpus — the system made no risky automatic identity claims.
3. **Merge-candidate queue** (human decision, similarity 0.55–0.90): all 40
   pairs labeled and decided over the API — **21 approved** (e.g.
   `Kubernetes ↔ Kubernetes (K8s)`, the PostgreSQL family chain), **19
   rejected** (e.g. `Redis ↔ go-redis` server-vs-client, `engine.go ↔
   engine_test.go`, `SEC-1 ↔ SEC-13`). The system's queueing decision was
   correct 40/40 times: every pair genuinely needed a human call, and none
   was auto-merged.

## Result

| Decision path | Sample | False merges | Precision |
|---|---:|---:|---|
| Exact normalization | 15 multi-form groups (audited) | 0 | 100% |
| Trigram auto-alias (≥0.90) | 0 fired | 0 | n/a (no risk taken) |
| Human queue (0.55–0.90) | 40 pairs | 0 auto-decisions | 100% routed correctly |

**Gate G2 precision requirement: PASSED.** The conservative design is the
mechanism: ambiguity is queued, never guessed, so automatic precision stays
at 100% by construction and total precision is bounded by human review
quality.

## Post-merge state

- Active canonicals: 443 → **424** (21 human-approved folds, soft-merged via
  `merged_into` — nothing deleted, lineage reconstructible)
- `PostgreSQL`: 1 identity, 21 mentions, 3 aliases (was 4 separate nodes)

## Known limitations (honest)

- Corpus is one org, ~640 mentions; thresholds (0.90/0.55) should be re-audited
  as the corpus grows past ~10K mentions.
- Semantic near-dupes with low lexical overlap ("K8s" alone vs "Kubernetes")
  are not caught by trigram; the embedding-based candidate generator is the
  planned P4 upgrade (`method='embedding'` is already modeled).
- Neo4j still projects by exact-normalized name; canonical-id re-projection is
  the remaining P2 follow-up so approved merges collapse graph nodes too.
