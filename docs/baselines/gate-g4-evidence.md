# Gate G4 Evidence — Reasoning & Learning (P4)

**Requirement:** a user correction visibly changes a subsequent answer.
**Verdict: PASSED** (2026-07-12/13, live demonstrations below).

## The gate demonstration (P4.3)

| Step | Observed |
|---|---|
| Ask: "Which LLM provider does Company Brain use for extraction?" | *"Company Brain uses the GLM provider…"* — citing the (genuinely stale) architecture doc |
| One feedback call: `rating=correction`, teaching the 2026-07-11 Qwen switch | correction stored as long-term memory with provenance |
| Re-ask, different phrasing | *"…the primary LLM provider is Qwen (Alibaba DashScope, model qwen-plus)… [long_term memory, confidence 1.00]"* |
| Re-ask, **cross-lexical** phrasing ("Which AI vendor supplies the model behind document processing?") | correction recalled **by meaning** (039 semantic recall) and cited as *"authoritative USER CORRECTION"* |

The stored documents still say GLM. The brain answers Qwen, cites why, and
survives rephrasing. Institutional memory now outranks stale documents —
with an audit trail.

## Phase items and their verification state

| Item | Verified how |
|---|---|
| 4.1 Critic/verifier | pass-verdicts live in trust traces (incl. partial-answer-plus-decline behavior). **Regeneration branch: unit tests only — carried as a known gap**, closes when a live draft first fails verification |
| 4.2 Multi-hop + ranking | `PostgreSQL↔Neo4j paths=3` rendered (post anchor-fix); crowded eval questions miss→rank 1; aggregate held |
| 4.3 Corrections | the gate demonstration above |
| 4.4 Implicit learning | thumbs_down moved memory: confidence 1.0→0.9, conflict 0→0.2, journaled (post double-silence fix) |
| 4.5 Discovery | 12 proposals, 2 human-approved edges materialized with provenance, 1 noise rejected |
| 4.6 DD-3 + semantic recall | DD-3 published; cross-lexical recall demonstrated above |

## Defects found by this phase's verification discipline

1. Learning handler discarded its error (double silence) — fixed, loud.
2. Connections anchor pairing could pair same-term matches — fixed, instrumented.
3. Grounding auditor blind to orchestrator context (found in G3, confirmed
   protecting G4's correction citations).
4. Ops: `docker logs --since` broken on the dev host; FORCE RLS blinds plain
   psql — both now procedural knowledge.

## Carried gaps (explicit)

- Critic regeneration: unit-covered, never observed live.
- Discovery precision measured on n=3 decided candidates — re-measure at n≥20.
- Eval run-to-run variance (retrieval) reduced by the retry fix but not
  re-quantified with repetitions.
