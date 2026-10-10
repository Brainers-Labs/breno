# Retrieval Quality — the 8D gate (seeded corpus, deterministic embedder)

**Question:** does a retrieval change make the product better? Answered by a
hermetic eval that runs in CI on every push, with no API key and no network, so
a retrieval regression fails the build instead of being noticed later.

This is a different instrument from `retrieval-baseline.md` (P1.5, Gate G1):
that one measures the live backend against a real corpus with the real
embedder and a 9-question golden set, and its job is to beat its own previous
number. This one is fixed, reproducible and adversarial, and its job is to
*hold a floor*.

## Method

- **Corpus** — `apps/api/internal/eval/testdata/corpus/`: 4 spaces, 60 small
  documents (747–960 chars) spread over every `source_type`, both visibilities,
  three owners, 12 tags, and dates from 2025-01 to 2026-08. 54 are chunked (they
  have an `evidence_chunk_embeddings` row, which is what the semantic and
  keyword arms read); 6 are stored without one, so the unchunked fallback stays
  exercised. Deterministic: the seed is derived from the embedder's name, so a
  given instrument always produces the same org and the same numbers.
- **Golden set** — 55 questions with expected document slugs: 22 paraphrases,
  10 identifier lookups, 10 filtered (16 of the 55 carry a `Filters` block),
  6 temporal, 7 unanswerable. The unanswerable ones matter as much as the rest:
  they are what the refusal guard is scored against.
- **Embedder** — `DeterministicEmbedder`: FNV-1a hashed bag of words with word
  bigrams, L2-normalised, 1024 dims. Deterministic and network-free, and
  deliberately weaker than a real model — it matches on words, not meaning.
  That bound is why the floors below are stated for the deterministic run,
  and why the same set runs nightly against the real provider.
- **Pipeline** — the production one, unchanged: `QueryAnalyzer` → the four arms
  (keyword, semantic, graph, metadata) → `RankingService`. The graph client is
  stubbed (Neo4j is not part of this harness) and the other three are real SQL
  against Postgres.
- **Reproduce:** `go.sh test ./internal/eval/ -run TestRetrieval -v`, with
  `TEST_PG_DSN` pointing at a database with the migrations applied. CI does
  this already. `EVAL_FUSION=rrf` A/Bs the other fusion mode locally;
  `EVAL_EMBEDDING=glm` switches to the real provider and turns the gate off.

**Floors:** hit@3 ≥ 80%, MRR ≥ 0.65. Below either, the build fails.

## 2026-10-09 — full-text keyword arm, filters in retrieval, RRF (Phase 8)

| Run | hit@1 | hit@3 | MRR | gate |
|---|---:|---:|---:|---|
| deterministic, weights (shipped) | 70.8% | **83.3%** | **0.757** | PASS |
| deterministic, rrf | 72.9% | **85.4%** | **0.788** | — |

The keyword arm is the change that moved this. It replaced
`extracted_text ILIKE '%<whole question>%'` — which matched only a verbatim
question and scored every match 0.80 — with `websearch_to_tsquery` over a
generated `tsvector` column, `ts_rank_cd` normalised to 0..1, a `pg_trgm`
fallback for identifiers, and an OR-of-content-words query alongside the
precise one.

### Why the OR query exists (measured)

`websearch_to_tsquery` ANDs the terms, and a natural-language question almost
never has every term in the document that answers it — the asker writes
"stages", the document says "rounds". An AND match therefore returns nothing
for the right document and something for whichever wrong document happens to
share more common words.

Two attempts, both recorded because the wrong one is the obvious one:

| Query form | hit@3 | MRR | unanswerable clearing the floor |
|---|---:|---:|---:|
| AND only (`websearch_to_tsquery`) | 77.1% | 0.701 | 5/7 |
| OR of *all* lexemes, in SQL | 68.8% | 0.632 | 7/7 |
| OR of content words, stopwords dropped in Go | **83.3%** | **0.757** | **2/7** |

The middle row is the trap: OR-ing in SQL looks like the fix and is worse than
what it replaces. With the `simple` configuration there is no stopword list and
no IDF, so `the`, `what` and `are` count for as much as `stages` — a long
document that merely contains the function words outranks the short passage
that answers the question. Dropping English function words and sub-3-character
tokens before building the tsquery is what makes the OR query useful.

`ts_rank_cd` normalisation flag 33 (adds a division by document length) was
also tried and rejected: hit@3 72.9%, MRR 0.674. The corpus's documents are all
of a similar size, so the division mostly demoted the answering passage
relative to shorter, less relevant ones. Flag 32 (rank/(rank+1)) is used alone,
which also puts the keyword arm on the same 0..1 scale as the semantic arm's
cosine similarity.

### Fusion A/B: weights vs RRF (8C)

Reciprocal-rank fusion ranks better on all three metrics, and it is **not**
shipped. The reason is the second row of the table below, which the ranking
metrics say nothing about.

Fusion changes two things at once: the order results come back in, and the
scale the evidence-first refusal guard reads. RRF deliberately discards score
magnitude — its scores are sums of 1/(k+rank), so they live near 0.03 — which
makes the weights-scale floor of 0.35 meaningless against them. Without a
fusion-aware floor, setting `SEARCH_FUSION=rrf` refused *every* question: the
product stops answering in a way that looks exactly like a working refusal.

So `Fusion.EvidenceFloor()` gives each mode its own floor, and RRF's is
`2/(k+1)` — the score two arms agreeing at the top produce. One arm's top hit
is 1/(k+1), and a floor there answers every question in the set, answerable or
not; two agreements is the smallest floor that is not degenerate.

| Run | floor | answered (answerable) | cleared (unanswerable) | guard accuracy |
|---|---:|---:|---:|---:|
| weights (shipped) | 0.3500 | 26/48 | 2/7 | **0.564** |
| rrf | 0.0328 | 22/48 | 1/7 | 0.509 |

**Decision: keep `weights`.** RRF ranks better but answers 4 fewer answerable
questions while clearing 1 fewer unanswerable one, and its overall guard
accuracy is 5.5 points lower. Trading the refusal guard — the behaviour that
distinguishes this from a chatbot — for +2.1 points of hit@3 is not a trade
worth making. RRF stays switchable and safe; `TestRetrieval_FusionAB` fails and
says which way to flip if a future change moves either side.

Two honest caveats on that table:

- Under RRF the floor is a knife edge. Its scores are quantised into a few
  discrete values (one arm, two arms, two arms plus a lower third), so the
  floor sits in a narrow band — a small drift in arm behaviour moves several
  questions across it at once. A guard on a quantised score is a step
  function, not a smooth relevance signal, and that fragility is a second,
  independent reason not to ship it.
- Neither mode separates answerable from unanswerable cleanly on this corpus;
  the deterministic embedder matches words, so an unanswerable question still
  shares vocabulary with 60 documents. weights at its floor is 31 questions
  right out of 55, which is a floor doing real work rather than a solved
  problem. The real-embedder run below is where a better separation would show
  up first.

### Nightly, real embedder

Same corpus and golden set, `EVAL_EMBEDDING=glm`, gate off — a provider's own
variance is not the repository's regression, and what is watched across nights
is the trend. Numbers are appended here by the nightly run.

| Date | Embedder | hit@1 | hit@3 | MRR | guard accuracy |
|---|---|---:|---:|---:|---:|
| _pending first nightly run_ | text-embedding-v3 | | | | |

## Regression watch

The gate fails the build on hit@3 < 80% or MRR < 0.65. Two things it cannot
see, and where to look instead:

- **Faithfulness** — that a cited passage actually supports the claim needs a
  real model, so it is LLM-graded nightly. What CI does assert is the part that
  holds whoever wrote the answer: every citation names a chunk that was
  retrieved, and auditing never leaves a grounded sentence uncited
  (`TestCitationFaithfulness_AuditedMarkersAreRetrieved`).
- **Latency at scale** — this corpus is 60 documents. p95 targets at 10k
  documents are measured by the load ladder (`load-ladder.md`).
