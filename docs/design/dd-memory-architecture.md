# DD-1/DD-2: Memory Architecture — Design Rationale (P3.6)

Folds the Master Plan's two design questions into the shipped P3 design:
**DD-1** — how data becomes wisdom in this system; **DD-2** — which human
cognitive mechanisms we imitate, and which we deliberately refuse.

## DD-1 — The data→wisdom ladder, mapped to mechanisms

| Ladder rung (§4) | Mechanism in BrainOS |
|---|---|
| **Data** | raw documents/messages from connectors and uploads (immutable, hash-deduped) |
| **Information** | evidence rows + chunk embeddings — retrievable statements with provenance |
| **Knowledge** | extracted entities/relationships resolved to **canonical identities** with confidence + temporal validity (ADR-009) |
| **Understanding** | the **Context Orchestrator**: composing memory + identity + evidence into one budgeted window is where isolated knowledge becomes situated understanding |
| **Wisdom** | deferred to P4/P5 by design: verified reasoning over understanding, and learning from outcomes. We refuse to label anything below that "wisdom" |

The ladder is enforced by confidence semantics (`docs/confidence-semantics.md`):
each rung can only be as certain as the rung below it.

## DD-2 — Cognitive mechanisms: imitated vs refused

**Imitated (because they solve real engineering problems):**

| Human mechanism | Implementation |
|---|---|
| Working memory (small, volatile) | `LayerWorking`, 2h TTL, fed by every answered question |
| Consolidation during "rest" | hourly worker: `usage ≥5 ∧ confidence ≥0.7` → promote to `LayerLongTerm` |
| Forgetting as hygiene | adaptive decay (30-day half-life) + TTL prune — an org that never forgets drowns in stale facts |
| Compression of episodes | expiring working memories are LLM-condensed into long-term **digests** before pruning (P3.4) — the episode is lost, the lesson is kept |
| Recency/frequency strengthening | recall bumps `usage_count` and recency; the multi-factor recall rank (confidence × freshness × corroboration × authority × usage × recency) |
| Association | term-level recall + canonical-identity lookup joining memory to the graph |

**Refused (because software should be better than the metaphor):**

- **No source amnesia** — humans forget where they learned things; every memory
  here carries provenance (history id, evidence refs) forever.
- **No confabulation under recall pressure** — empty recall returns an empty
  section; the answer path degrades to pure evidence, never to invention.
- **No unbounded plasticity** — memory influences ≤15% of the context window;
  evidence always dominates. A brain that trusts its memories over its
  documents drifts.
- **No silent rewriting** — promotion/pruning/compression are evented
  (`Memory.Reinforced/Forgotten/…`) and consolidations are journaled.

## Tier mapping (blueprint §6/§18 → shipped stores)

| Blueprint tier | Store | Fed by | Status |
|---|---|---|---|
| Working | `memory_records(layer=working)`, 2h TTL | every Ask Brain answer (P3 observe loop) | ✅ live |
| Episodic | Q&A observations + `DecisionMemory` | asks now; decisions when P5 workflows run | 🟡 partial |
| Semantic | `memory_records(layer=long_term)` | consolidation promotion + compression digests | ✅ machinery live |
| Procedural | `ExecutionMemory` | agent executions (P5) | 🟡 store ready, feed at P5 |
| Organizational | `layer=organizational` | curated/company-wide facts (P6 collaboration) | 🟡 store ready |

## Known limitations (honest)

- Recall is substring-based (foundation phase); embedding recall is the P4
  upgrade path, same pattern as retrieval's chunk vectors.
- Promotion thresholds (5 uses / 0.7 confidence) are unvalidated defaults —
  revisit once organic usage accumulates.
- Compression digests are per-hour batches, one level deep; the blueprint's
  full hierarchy (digests-of-digests) is P8 §34 territory.
