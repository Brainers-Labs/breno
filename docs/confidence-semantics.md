# Confidence Semantics — P1.2 (Gate G1)

Authoritative definition of what a confidence score *means* in BrainOS, how
it is computed, where it is stored, and how consumers must interpret it.
P2's edge-level confidence/provenance work builds directly on this.

## Scale and bands

All confidence values are floats in **[0.00, 1.00]**, interpreted with the
bands from the Domain Model specification:

| Band | Range | UI / consumer treatment |
|------|-------|-------------------------|
| Very High | 0.95 – 1.00 | present as fact |
| High      | 0.80 – 0.94 | present normally |
| Medium    | 0.60 – 0.79 | present with source emphasis |
| Low       | < 0.60      | flag for special UI treatment; candidates for human review |

## How extraction confidence is computed (`internal/ai/confidence`)

Per-chunk, four independent signals (see `confidence.Compute`):

```
Overall = 0.40 × ModelScore          # avg entity/relationship confidence the model self-reports
        + 0.25 × CompletenessScore   # penalises extractions with no entities or no evidence
        + 0.20 × ValidationScore     # penalises validated-but-degraded outputs (type coercions)
        + 0.15 × EvidenceQuality     # quality of source snippets backing the extraction
```

Document-level confidence is the mean of its chunk scores
(`confidence.Aggregate`), persisted on `ai_analysis_results`.

## Where confidence lives (single source of truth per layer)

| Column | Table | Meaning |
|---|---|---|
| `confidence_score` | `ai_entities` | model-reported confidence for the extracted entity |
| `confidence_score` | `ai_relationships` | model-reported confidence for the extracted edge |
| `confidence_score` | `evidence` | quality of the extracted source text |
| `confidence_score` | `ai_analysis_results` | aggregated document-level extraction confidence |
| `confidence` | `search_history` | answer confidence returned by Ask Brain |
| `semantic_confidence` | `trust_scores` | trust engine's grounding assessment |
| `decision_confidence` | `graph_health_scores` | digital-twin health input |
| `confidence` | `memory_records` | memory-record strength |
| `confidence_bounds` | `reasoning_traces` | reasoning engine uncertainty interval |

## Rules for consumers

1. **Never invent confidence.** A value must trace to one of the computations
   above; defaulting to 1.0 (or 0.0) silently corrupts every downstream
   aggregate (twin health, trust, ranking).
2. **Confidence composes multiplicatively across hops.** An answer built on a
   0.8 entity via a 0.7 edge is not 0.8-confident; reasoning-layer work (P4)
   must not average away weak links.
3. **Low-band items stay visible.** They are flagged, not hidden — the
   evidence-first principle means users see uncertain knowledge with its
   uncertainty, rather than a silently curated subset.
4. **Ranking may use confidence as a factor but must not let it dominate**
   freshness/semantic relevance (see the retrieval baseline doc for the
   current blend and its known crowding issue).
