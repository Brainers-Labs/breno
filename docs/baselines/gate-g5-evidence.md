# Gate G5 Evidence — Agents & Autonomous Workflows (P5)

**Requirement:** the flagship workflow runs unattended, produces a correct
digest, and pauses for approval where required.
**Verdict: PASSED** (2026-07-12, live run `b15ee90e…`).

## The live run

| Step (blueprint role) | Agent | Result |
|---|---|---|
| research (Researcher) | `DigestResearcher` — real SQL over the live knowledge base | ✅ findings: 12 docs/7d, 444 edges, 256 pending proposals, 155 questions, 44 low-confidence, 1 correction, top entities |
| write (Executor) | `DigestWriter` — LLM drafts from findings only | ✅ |
| critique (Critic) | `DigestCritic` — verifies digest against findings | ✅ pass |
| **human_approval** | engine-native suspension | ✅ **run Suspended; resumed only by explicit API approval** |
| publish (Executor) | `DigestPublisher` — ingests the digest into the knowledge pipeline | ✅ `org-digest-2026-07-12.md` — the digest itself becomes knowledge |
| memorize (Memory) | `DigestMemory` — ExecutionMemory (procedural tier) + long-term record | ✅ both rows verified |

**Digest quality:** every number in the digest traces to the findings, and it
volunteered a real insight: *"~42% of new connections are still unvalidated…
the system is ingesting rapidly but lagging in sense-making"* — an accurate
read of the org's actual curation backlog.

## Engine defects found and fixed by this gate (run 1 failed honestly)

1. **`SubmitRun` never scaffolded steps** — every workflow "succeeded" with
   zero steps executed. Definitions now materialize as dependency-ordered
   steps.
2. **`task.OrgID = uuid.Nil`** — agents had no tenant scope.
3. **Context merge was dead** — `GetRun(uuid.Nil, …)` matched nothing, so
   step outputs never reached dependent steps; and a nil initial context
   marshalled to JSON `null`, poisoning the accumulator.

## Phase items

- 5.1 named roles: Researcher / Executor(Writer, Publisher) / Critic / Memory
  — real implementations, registered ✅ (Planner: the static DAG is the v0
  plan; runtime planning via agent_plans/orchestrator is carried to P8 scope)
- 5.2 decomposition + retry: DAG execution with per-step retries ✅
  (semantic-retry-with-critique is carried; current retry is count-based)
- 5.3 approval gates: engine-native suspension proven live ✅; per-step
  governance enforcement already mandatory (H1.6)
- 5.4 flagship digest: proven live ✅

## Carried gaps (explicit)

- Runtime (dynamic) planning; semantic retry guided by failure content.
- Scheduling: the digest runs on demand; a weekly cron trigger is UI/ops work
  (P7) — the engine side is done.
