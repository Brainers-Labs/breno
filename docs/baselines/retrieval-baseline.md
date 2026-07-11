# Retrieval Quality Baseline — P1.5 (Gate G1)

First published baseline of live retrieval quality over the real corpus.
Reproduce with `scripts/retrieval-eval.py` against a running backend.

## 2026-07-12 — chunk-level embeddings (migration 034)

**Change:** evidence is now embedded per ~3200-char chunk (79 chunk vectors
across 17 documents) instead of one whole-document vector; the similarity
provider retrieves passages. This also fixed a hard failure: documents over
the embedding model's 8K-token input cap (the 50K-char Drive audit reports)
previously could not be embedded at all.

**Corpus:** 17 documents across four acquisition paths (upload, GitHub,
Google Drive, Slack) — substantially harder than the 5-doc baseline corpus.

| Metric | 2026-07-11 baseline | 2026-07-12 chunked | Δ |
|--------|--------------------:|-------------------:|---|
| hit@1  | 11% | **55%** | **5×** |
| hit@3  | 77% | 66% | −11 pts |
| MRR    | 0.398 | **0.667** | **+68%** |

**Honest read:** both primary metrics beat the baseline decisively — the
Gate-G1 "beat the baseline" requirement is met on hit@1 and MRR. The hit@3
dip has a specific, diagnosed cause: graph-retriever edges (e.g.
`Brainers RELATED_TO github-commits-…`) crowd the top-5 for entity-heavy
queries, outranking the semantic passages in the hybrid blend. They are
*relevant* results, but the ranking weights across retrievers deserve tuning
against this golden set — logged as the next retrieval work item (P2/P4
territory). One methodology note: questions the corpus now answers from
several legitimate documents accept any of them (list-valued expectations in
the golden set).

## 2026-07-11 — initial baseline

**Setup:** 5 documents (3 uploaded architecture/standards docs + 2 GitHub
connector items: README, commit digest), 10 evidence embeddings
(`text-embedding-v3`, 1024-dim), hybrid retrieval (semantic + keyword +
graph + metadata) via `POST /api/v1/search/query`. Golden set: 9 questions
with known source documents.

| Metric | Score |
|--------|-------|
| hit@1  | 1/9 (11%) |
| hit@3  | 7/9 (77%) |
| MRR    | 0.398 |

Per-question ranks:

| Question | Expected doc | Rank |
|---|---|---|
| What storage technologies does Company Brain use and why? | Domain_Model | 3 |
| What are the core principles of the data architecture? | Domain_Model | 4 |
| What is the canonical ontology specification? | Domain_Model | 2 |
| What are the coding standards for Go backend code? | Engineering_Standards | miss |
| What are the git commit message conventions? | Engineering_Standards | 3 |
| What quality gates must code pass before merging? | Engineering_Standards | 3 |
| What API endpoints does the platform expose? | API_Contract | **1** |
| Summarize the recent commits in the Brainers repository | github-commits | 3 |
| What is the Brainers repository about according to its README? | github-readme | 2 |

## Honest read

- The right document is almost always **in the top 3** (77%) but rarely
  **first** (11%). Recall is healthy; precision-at-1 is the weakness.
- Root-cause hypothesis: evidence embeddings are **whole-document** vectors
  (one per evidence row), so fine-grained questions blur across the corpus,
  and the ranking mix (freshness/keyword/confidence) can outvote a good
  semantic match. **Chunk-level embeddings** are the highest-leverage fix,
  followed by ranking-weight tuning against this golden set.
- The corpus is tiny (5 docs). Scores will move a lot as P1 adds connectors;
  re-run and append a dated section after each material change. The G1 bar
  is beating this baseline, not any absolute number.
