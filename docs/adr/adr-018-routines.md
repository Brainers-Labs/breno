# ADR-018: Routines — governed agents on a schedule

- Status: Accepted (2026-09-28)
- Related: [ADR-013](adr-013-governed-agents-and-approvals.md), [ADR-017](adr-017-governed-mcp-gateway.md); Master Documentation 02 §Routines, 05 §Workflow strategy, 16 (glossary)

## Context

The docs define a routine as "a scheduled or recurring instruction". It has a trigger, timezone, schedule, agent, instructions, input sources, output destination, approval requirement and execution history (02 §Routines).

The plan's Phase 4 acceptance: "a routine runs on schedule, respects the agent's approval policy, and its failures appear in history and notifications".

Breno has governed agents (ADR-013) and leader-elected background singletons on Postgres advisory locks. It has no Temporal yet, which 05 names as the owner of durable workflows.

## Decision

1. **A routine = a governed agent + fixed instructions + a schedule.**
   - Schedule: weekly days and times, or a five-field cron, in an IANA timezone.
   - Destination: `notify` (results in the owner's notifications) or `history`.
   - Plus a run history.
   - Input sources are what the agent's runtime already retrieves: workspace evidence, and the tools it is granted.
2. **Runs as its owner, under the agent's policy.**
   - Each run launches the agent exactly like a manual launch: `agentdefs.Launch` with the owner's *current* role. The agent's approval policy therefore decides what runs and what waits in Approvals.
   - A routine never has more authority than its owner has now. An owner who left, or became a viewer, pauses it.
3. **Exactly once per slot.**
   - The scheduler ticks every 30s on the replica holding the routines advisory lock.
   - Each slot is claimed by inserting a run with a unique `(routine, scheduled_for)`. A second replica, a lost lock or a restart can't fire a slot twice.
   - Advancing `next_run_at` is compare-and-set on the slot.
4. **No surprise late runs.**
   - A slot found more than 30 minutes late (Breno wasn't running) is recorded as *skipped*, not run late. Missed slots collapse into that one record.
   - Resuming a paused routine schedules from now.
   - Runs are at least 15 minutes apart: a routine is an instruction, not a polling loop.
5. **Failures are visible and don't repeat forever.**
   - Every failure is recorded in the run history and sent to the owner's notifications, whatever the destination. That covers an agent error, a run that never started (5 min) and a run that didn't finish (30 min).
   - Proposals waiting for approval also always notify.
   - Failures that won't fix themselves pause the routine with a readable reason instead of failing every slot: agent paused or archived, launch denied by policy, owner no longer a member.
   - All timestamps the timeouts compare come from the scheduler's clock, not the database's, so clock skew can't trigger them.
6. **Permissions.**
   - Members and above create routines they own. The owner, or a workspace owner or admin, can change, pause, run or delete one. Viewers read only.
   - Tables are tenant-isolated by RLS; every change and every run outcome is audited.

## Temporal

This deliberately doesn't adopt Temporal. A routine run is one agent task, already bounded (5-minute task timeout, retries in the orchestrator). The only durable state is the schedule and the claim, and both live in Postgres with exactly-once semantics.

Temporal (05) remains the target for long-running, multi-step workflows. The scheduler sits behind `Service.Tick`, so moving routine triggering to Temporal Schedules later is a change to the caller, not to the model.

## Consequences

- Agents can now act unattended, but only within their policy. Nothing above the agent's autonomy level runs without a person approving it.
- Routines depend on the agent staying active; pausing an agent pauses its routines on their next slot.
- Not yet built:
  - delivery to channels other than notifications (a routine's agent can already *propose* posting to Slack under its grants)
  - calendar view of upcoming runs
  - event triggers (for example "when a meeting ends")
