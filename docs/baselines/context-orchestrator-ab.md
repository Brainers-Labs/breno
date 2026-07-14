# Context Orchestrator A/B — Gate G3 Evidence

**Requirement:** the assistant answers measurably better with the orchestrator
ON vs OFF, everything else equal.
**Verdict: PASSED** (final run 2026-07-13, pre-registered criteria).
Reproduce with `scripts/orchestrator-ab.py`.

## Protocol

Two question classes, both arms running the identical sequence with only the
per-org `context_orchestrator` flag differing; 2 repetitions per paraphrase;
working memory cleared between arms.

- **Class A** — evidence-answerable paraphrase pairs (6): seed question, then
  a paraphrase. Tests non-inferiority on the corpus retrieval already serves.
- **Class B** — memory-dependent questions (3 pairs): the follow-up references
  the *conversation* ("what did I previously ask you about…"), not the
  documents. Tests the capability the orchestrator exists to add.

## Final-run results

| Metric (uncontaminated) | OFF | ON |
|---|---|---|
| Class A grounding score (audit) | **0.846** | **0.842** — parity |
| Class A refusals | 2 | **0** |
| Class A latency | 19.2s | 17.6s |
| **Class B answered** | **2/6** | **5/6** |

Notable: one class-A paraphrase was refused by OFF in **all six attempts
across three runs** while ON answered it with grounded answers every time —
memory recall counting toward answerability (PR #37) genuinely rescues
evidence-thin questions without inventing content (grounding parity held).

**Excluded metric:** the reported-confidence paired sweep (5 wins / 0 losses)
is floored by `MemoryEvidenceScore` when recall fires — the treatment writes
part of its own metric — and is therefore *not* used as passing evidence.

## What the A/B found along the way (three runs, three real defects)

1. **Run 1:** the grounding auditor never saw orchestrator context → every
   memory-informed statement scored as hallucination (pair confidence
   0.472→0.100). Fixed: auditor receives the generator's full labeled
   context (PR #37).
2. **Run 2:** the evidence-first refusal ran before context assembly →
   memory-only questions structurally refused in both arms. Fixed: sections
   assemble first; strong recall counts toward answerability at 0.55
   (PR #37).
3. **Run 3:** run-to-run refusal flapping traced to `HybridRetriever`
   silently swallowing per-arm errors — a transient embedding timeout
   deleted the semantic arm invisibly. Fixed: loud degradation logs +
   semantic retry + longer client timeout (PR #38). Also caught: the
   confidence-metric contamination above, by pre-registering the verdict
   criteria before looking at run data.

## Honest limitations

- n is small (6+3 pairs, 2 reps); the corpus is one org. Re-run as usage
  grows; the paired protocol and question classes are reusable as-is.
- Class B pair quality varies: one OFF "answer" to a conversational question
  came from loosely-related document evidence — arguably worse than refusing.
  Answer-quality judging (LLM-judge) is the P4 eval upgrade.
- Recall remains substring-based; embedding recall (P4) should lift class B
  further.
