# DD-4: The Infinite-Context Program (P8)

The blueprint asks for "infinite context." No model has infinite context, and
none will — so this document defines what BrainOS actually promises, how the
shipped architecture delivers it, what is measured, and what comes next.

## The claim, stated honestly

**The organization's usable knowledge is unbounded; the model's window never
has to be.** Every answer is composed from a *fixed* token budget filled by
retrieval and memory systems whose backing stores scale with the organization,
not with the window. Context is infinite in the same sense a library is
infinite to a reader with a desk: the desk stays the same size; the building
grows.

## How the shipped system delivers it (all gate-verified)

| Layer | Mechanism | Bound | Evidence |
|---|---|---|---|
| Evidence | chunk-level embeddings + HNSW; hybrid retrieval (semantic/keyword/metadata/graph) | corpus-size independent budget slice | retrieval baseline; **load ladder (100→10k docs)** |
| Identity | canonical entity layer; ≤2-hop graph reasoning over merged identities | ≤300 tokens | G2, G4 evidence |
| Memory | working → long-term → organizational tiers; consolidation promotes (usage≥5 ∧ conf≥0.7), prunes, and LLM-compresses expiring records into digests | ≤450 tokens | G3 A/B, G4 corrections |
| Orchestration | Context Orchestrator assembles memory + graph + evidence under one 3000-token budget, authoritative corrections first | 3000 tokens total | G3 A/B (class-B 2/6→5/6) |
| Hygiene | pruning jobs remove orphaned vectors, evidence of long-deleted docs, stale rejected candidates (P8) | keeps stores lean | hygiene run report |
| Time | temporal edges + as-of queries — context can be assembled *as of any date* | unchanged budget | G2 time travel |

Two properties make the budget honest rather than lossy:

1. **Selection is learned, not just similar.** Corrections outrank documents
   (G4); contested facts resolve to attributed truth (G6); feedback moves
   memory confidence. What enters the window improves with use.
2. **Compression is provenance-preserving.** Consolidation digests carry links
   to what they compressed; the grounding auditor sees the same context the
   generator saw, so shrinking never silently launders facts.

## What the load ladder measures (the scaling contract)

For each rung (100 / 1k / 10k documents): needle retrieval hit@1/hit@5,
semantic-arm latency p50/p95, and end-to-end grounded-answer correctness.
Published in `docs/baselines/load-ladder.md`; the contract is that **quality
holds and latency grows sub-linearly** as the corpus grows 100×. Regressions
are announced, not absorbed (DD-3 obligation).

## The program (beyond current scope, in order)

1. **Corpus growth**: re-run the ladder at 100k with pgvector partitioning or
   a dedicated ANN store if p95 breaches 200ms.
2. **Session growth**: conversation-length independence — episodic summaries
   feeding working memory so multi-hour sessions stay inside budget.
3. **Budget learning**: replace fixed 450/300/evidence splits with per-question
   allocation learned from feedback outcomes.
4. **Cross-org knowledge** (opt-in): federation without pooling — spaces and
   RLS proved the isolation primitives.

## Anti-claims

We do not claim: unlimited model windows, lossless recall of every token ever
ingested, or answer quality independent of curation. Infinite context is a
**system property with a measured budget**, not a model feature.
