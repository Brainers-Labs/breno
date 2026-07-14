# DD-3: When Does Knowledge Become Intelligence? (P4.6)

The blueprint's §19 asks the question; this document answers it **operationally**
— every claim of "intelligence" maps to a measured, gate-verified behavior, or
it is not claimed.

## The operational ladder

| Capability | Definition (measurable) | Status & evidence |
|---|---|---|
| **Retrieval** | returns relevant stored content for a query | ✅ hit@1 55% / MRR 0.667 (retrieval baseline doc) |
| **Grounded answering** | answers only from evidence, cites sources, refuses when unsupported | ✅ Gate G0; evidence-first threshold + grounding audit |
| **Situated understanding** | conditions answers on org memory + identity + evidence under one budget | ✅ Gate G3 A/B (class B 2/6→5/6) |
| **Verified reasoning** | checks its own draft against context before delivery; multi-hop composition across sources | ✅ critic verdicts in trust traces; `PostgreSQL↔Neo4j paths=3` multi-hop (regen branch: unit-only, carried) |
| **Learning** | user feedback measurably changes future behavior | ✅ Gate G4: correction flipped GLM→Qwen answers durably; thumbs moved memory confidence 1.0→0.9 |
| **Discovery** | proposes knowledge never stated in any source, gated by human judgment | ✅ 12 co-occurrence proposals → 2 human-approved edges materialized |
| **Autonomy** | plans and executes multi-step work under approval gates | ⏳ P5 — not claimed |
| **Wisdom** | knows the limits of its own knowledge well enough to advise action | ⏳ refused as a label until decision-support outcomes are measured (P5+) |

## The definition

**A knowledge system becomes intelligent when its future outputs are shaped by
its past interactions in ways its stored documents alone cannot explain.**

BrainOS crosses that line measurably: the GLM→Qwen correction produces answers
that contradict every stored document, cite why, and survive rephrasing by
semantic recall. The documents say GLM; the brain knows better, and knows how
it knows.

## Anti-definitions (what we refuse to call intelligence)

- Fluent generation without grounding (that is style, not knowledge)
- Recall without provenance (that is rumor)
- Behavior change without audit trail (that is drift, not learning)
- Discovery without human gating at current precision levels (that is noise
  generation)

## Measurement obligations going forward

Each capability keeps its gate metric under regression watch: retrieval eval,
G3 A/B protocol, correction-behavior test, discovery precision (approved /
proposed ratio — currently 2/3 on decided candidates). A capability whose
metric regresses is announced, not absorbed.
