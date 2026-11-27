# ADR-021: Breno is a Company Operating System

**Status:** Accepted
**Date:** 2026-11-15
**Supersedes:** the product framing in `docs/mvp/feature-inventory-and-milestones.md`
**Decision record:** `docs/product/DECISIONS-2026-11-15.md`

## Context

Breno began as a Company Brain, then narrowed to an MVP: Knowledge Preservation &
Portability. That MVP produced a strong substrate - capture, retrieval, organizational
memory, a knowledge graph, tenant isolation, sensitivity labels, audit, connector
ingestion, governed agent definitions, approvals and a workflow DAG - but the agency
layer was deliberately hidden and only partly executable.

The owner has decided the product is now a **Company Operating System**: a governed
intelligence layer that connects to a company's tools, understands its people, knowledge,
customers and decisions, and runs an AI workforce ("employees") that acts with permission.

## Decision

1. **Scope.** The plan of record becomes `docs/product/COMPANY_OS_SCOPE.md`. The MVP
   becomes the memory substrate. Agents, routines, workflows, approvals, skills, plugins,
   artifacts, brands, business brains, commitments and actions become product surfaces,
   shipped behind a `company_os` feature flag and surfaced stage by stage.
2. **Approvals.** Every action is risk-classified. R2+ requires a human; R3+ (money, HR,
   contracts, data deletion) requires two humans, step-up MFA and audit. Code changes are
   R6: the employee opens a pull request and waits for human review; it never merges,
   deploys or holds production secrets.
3. **Architecture.** Use DeepSeek Harness (DSH) as the execution kernel: the agent loop,
   tools, subagents, workflows, skills, MCP, office skills and provider layer. Breno builds
   the control plane around it: durable sessions and events, company model, approvals,
   budgets, audit, connectors/actions and the MCP bridge. DSH runs one process per session
   in a container behind a JSON-RPC SDK seam, pinned to an exact version.
4. **Company model.** Add structured departments, positions, reporting lines, goals, KPIs,
   processes, policies, customers and vendors, populated first from Google Workspace /
   Microsoft 365 directory and HubSpot / Salesforce.
5. **Deployment and data.** Breno cloud is the default. Persistent memory lives on the
   server; devices hold cache and working data only. Custom deployment is the same stack
   in the customer's cloud or on-prem.
6. **Commercial open source.** New Breno code (DSH profile, SDK bridge, plugin/skill
   spec) is Apache-2.0. DSH packages are used under their MIT/BSD licenses with notices.
   Shipped third-party dependencies must be MIT/Apache/BSD/ISC/MPL; no AGPL/SSPL/source-
   available components in the distributed product without legal review.
7. **Pricing.** Coins for individuals; per-seat subscription with included employees and
   coins for teams; annual custom deployment; agent count and external models are explicit
   dimensions.

## Consequences

- The "hidden, not deleted" policy is replaced by "surfaced in stages".
- The first build is the DSH adapter, the durable session record, the MCP bridge, the
  approvals inbox, the employee builder and the coding employee PR flow - not more
  knowledge features.
- The product needs new schema (company model, sessions/events/jobs, seats/plans), a new
  voice service, a desktop client and a billing/subscription system.
- `AGENTS.md`, `README.md`, `ENGINEERING_PRINCIPLES.md` and the MVP inventory now point to
  the new plan of record; the MVP documents remain historical.

## Alternatives considered

- **Stay an MVP and keep the agency layer hidden.** Rejected: it leaves the product as a
  knowledge tool and contradicts the owner's vision.
- **Embed a Python agent framework (OpenHands/LangGraph) as the core.** Rejected: a second
  runtime, deployment and security model; use them as references and optionally as a
  sandboxed coding worker.
- **Local-first persistent memory on the device.** Rejected: multi-device sync and team
  coherence are harder than the value; server-side memory with local cache is the chosen
  trade-off.
- **Copy the JARVIS repositories.** Rejected: Microsoft JARVIS is a 2023 research system
  (MIT, useful as a reference); the "autonomous OS" JARVIS has no license, so it cannot be
  reused commercially.
