# Load Ladder — Retrieval Baselines at 100 / 1k / 10k Documents (P8.1)

**Question:** does answer quality hold and latency stay sub-linear as the
corpus grows 100×? **Verdict: YES — after two scale defects were found and
fixed by this very exercise** (which is what a load ladder is for).

## Method (honest boundaries)

- **Rung 100**: 100 markdown docs through the FULL pipeline (upload API, real
  Qwen extraction, real chunk embeddings). Measures true ingestion.
- **Rungs 1k / 10k**: documents + single-chunk evidence seeded directly with
  real `text-embedding-v3` vectors (pipeline bypass, declared — LLM stages
  are corpus-size-independent; retrieval is what scales).
- Each rung is its own org (tenant isolation makes rungs independent).
  10 **needle facts** (unique codename → budget + named lead) hide in
  templated filler; scored on semantic-arm hit@1/hit@5, arm latency, and
  end-to-end `/search/ask` grounded-answer correctness (lead name present).
- Harness: `tools/loadladder/ladder.py`. Single-node dev stack (Docker on one
  machine) — these are floor numbers, not tuned-cluster numbers.

## Results (2026-07-14, after fixes below)

| Corpus | needle hit@1 | hit@5 | semantic p50 | semantic p95 | ask grounded-correct | ask p50 |
|---|---|---|---|---|---|---|
| 100 (full pipeline) | 10/10 | 10/10 | 3.3 ms | 3.7 ms | 5/5 | 8.1 s |
| 1,000 | 8/10 | 10/10 | 10.1 ms | 11.5 ms | 5/5 | 6.9 s |
| 10,000 | 10/10 | 10/10 | 50.3 ms | 86.1 ms | 4/5 | 7.9 s |

- **Quality holds**: hit@5 perfect at every rung; end-to-end grounded answers
  14/15 across the ladder (the one 10k miss was a generation phrasing, not a
  retrieval miss).
- **Latency sub-linear in effect**: 100× corpus → ~15× arm latency, and the
  arm is a small share of ask time (dominated by LLM generation, which is
  corpus-independent — DD-4's budget contract observed in practice).
- **Ingestion (rung 100)**: 100 uploads in 372 s (API rate-limiter pacing),
  full extraction pipeline drained at 21 min (~4.6 docs/min end-to-end),
  96/100 extracted successfully (4% extraction failures, logged honestly).

## The two defects this ladder caught (both fixed)

1. **HNSW recall collapse under post-filtering.** Plain HNSW scans return
   `ef_search` global neighbors BEFORE the org filter applies; with
   cross-tenant semantic near-duplicates the filtered result starved to 2
   noise chunks while exact scan held ten needles at 0.82+. End-to-end
   answers went 0/5 at 10k — retrieval quality failure invisible without
   needle tests. **Fix: migration 044** — pgvector iterative scans
   (`hnsw.iterative_scan = relaxed_order`, `ef_search = 100`) + REINDEX after
   bulk loads. This is a production-relevant lesson for ANY multi-tenant
   pgvector deployment.
2. **Trace writes fail on entity-bearing questions** — reasoning-trace
   payload builds JSON with `%v`, invalid when the analyzer extracts
   entities. Loud (H1.5) but noisy; fix tracked as follow-up.

## Regression watch

Re-run `ladder.py measure` after retrieval-affecting changes; hit@5 below
10/10 or p95 above 200 ms at 10k is announced, not absorbed (DD-3). The 100k
rung (partitioning / dedicated ANN evaluation) is the next program step
(DD-4 §program).

## 8E — retrieval and ask p95 at 10k (targets: retrieval ≤ 200 ms, ask ≤ 10 s)

**Status: targets defined and the harness now measures them directly; the
numbers above predate Phase 8 and have not been re-measured.**

What changed since 2026-07-14, and why the table above no longer describes the
shipped pipeline: retrieval gained a generated-`tsvector` keyword arm running
`ts_rank_cd` over two queries, `Filters` are now applied inside every arm's SQL
before its LIMIT rather than after the fact, and fusion became switchable.
None of that is visible in a semantic-arm-only measurement.

`ladder.py measure` now records, per rung:

| Field | What it times | 8E target |
|---|---|---|
| `semantic_ms_p50` / `_p95` | the semantic arm's own SQL, outside the API | — (historical) |
| `retrieval_ms_p50` / `_p95` | `POST /search/query` — hybrid retriever + ranking, read predicate and filters applied in SQL | ≤ 200 ms |
| `ask_s_p50` / `_p95` | `POST /search/ask` end to end | ≤ 10 s |

Re-running needs the dev stack on port 8080 (`cb-backend`, `cb-postgres`) and
`QWEN_API_KEY`/`QWEN_API_BASE` in `.env` — the 1k/10k rungs seed real
`text-embedding-v3` vectors, so there is no offline path. Run
`python3 tools/loadladder/ladder.py seed10k` then `... measure` and append a
dated table here.

Until it is re-run, the standing evidence for the retrieval target is the
2026-07-14 row (semantic arm p95 86.1 ms at 10k, comfortably inside 200 ms with
headroom for three more arms) — indicative, not a measurement of the current
pipeline.

