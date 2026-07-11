# Retrieval Quality Baseline — P1.5 (Gate G1)

First published baseline of live retrieval quality over the real corpus.
Reproduce with `scripts/retrieval-eval.py` against a running backend.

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
