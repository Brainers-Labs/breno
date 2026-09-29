# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Two audiences share this app, on separate tracks:

- **Personal users**: individuals using Breno as a private intelligence layer —
  library, notebook, search/ask, quiz/review.
- **Organization members**, on a shared org deployment. Within an org, two
  levels:
  - **Org admins/IT**: manage the org's Breno deployment — invite/remove
    users and set roles, review the audit trail, monitor Trust Layer
    alerts/knowledge conflicts, manage connectors and API keys, handle GDPR
    compliance requests (export/erase), configure AI provider settings, watch
    usage against plan limits.
  - **Regular org members**: have broad read access across most of the
    Enterprise Dashboard (usage, audit trail, connectors, providers, etc.) —
    only the genuinely sensitive surfaces (Settings, Compliance/GDPR actions,
    API Keys) are admin-gated.

## Product Purpose

Breno is an Intelligence Operating System — it draws every document, chat,
and message a person or organization has into one connected knowledge graph,
so a direct question gets a reasoned, grounded answer instead of a pile of
search results. The Enterprise Dashboard is the control plane for an org's
deployment of that system: visibility and control over who has access, what
the system is doing, how much it's being used, and whether it's trustworthy.

## Positioning

Not a search tool (returns links) and not a generic LLM chatbot (no grounding
in an org's own knowledge). Breno's answers are grounded in and cited against
the org's actual documents/conversations, with a Trust Layer that flags
hallucination risk and knowledge conflicts rather than presenting every
answer as equally certain.

## Operating Context

Org admins check the dashboard periodically (not continuously like a NOC) —
after onboarding new hires, when investigating a flagged trust/security
alert, when reviewing monthly usage against plan caps, or when responding to
a compliance request. Regular members check it more casually (their own
usage, recent audit activity, connector status). This is an internal admin
tool, not a marketing surface — trust and legibility matter more than
persuasion.

## Capabilities and Constraints

Real backend surfaces confirmed this session (do not fabricate data beyond
these — see Evidence on Hand):
- **Usage metering**: 6 named metrics (rag_query, llm_tokens,
  document_ingest, agent_run, workflow_run, connector_sync) plus
  media_transcription_seconds, org-aggregate and per-member breakdown. No
  week-over-week trend/delta exists yet at the API level.
- **Trust Layer**: alerts with a real `severity` field (low/medium/high/
  critical declared; high/medium are what's currently observed being
  emitted), knowledge conflicts (pending_review/resolved), and a metrics
  summary (avg latency, avg hallucination score, query/alert/conflict
  counts).
- **Audit log**: rich fields (actor, action, resource, endpoint, method,
  duration, IP, free-text outcome), paginated/filterable/searchable, CSV
  export.
- **Connectors**: real health/state/metrics per connector; no "category"
  grouping exists in the backend today.
- **Decision queue counts** and **graph statistics** (entities, relationships,
  documents processed) are available as ready-made stat sources.
- **Memory/Pattern Discovery is a stub**: `GET /memory/patterns` currently
  always returns 4 hardcoded seed patterns — real-looking but fabricated.
  Never present its output as a genuine insight without disclosure.

## Brand Commitments

Name/wordmark: **Breno** (a product of Brainers Labs). Marketing/landing
surfaces already use a dark violet/electric/neon gradient identity
(`violet #8A5CF6`, `electric #6366F1`, `neon #3D9BFF`, `av-canvas #0A0A0F`,
`av-surface`, `av-gradient`) with glassmorphism cards. The Enterprise
Dashboard currently uses a separate, older light-mode-first palette
(`primary`/`accent`/`success`/`warning`/`error`/`info`) — this rebrand
brings the dashboard onto the same dark violet/electric/neon identity as the
rest of the product, full re-theme (not a partial/new-elements-only pass).

## Evidence on Hand

- A real reference dashboard screenshot the user shared (stat-pill strip,
  radar/coverage chart, severity bar breakdown, insight cards) as visual
  inspiration — not literal content to copy (its "customers"/security-control
  categories don't exist in Breno; adapted to Breno's real data instead).
- Exact backend field names and route paths gathered via direct code reading
  this session: `apps/api/internal/interfaces/http/trust_handler.go`,
  `apps/api/internal/metering/metering.go`, `apps/api/internal/application/
  platform/audit_service.go`, `apps/api/internal/connector/domain/
  connector.go`, decisions/graph statistics handlers.
- No fabricated customers, testimonials, or benchmarks exist or should be
  introduced anywhere in this surface.

## Product Principles

- Never show a number or insight that doesn't trace back to a real query —
  Pattern Discovery's stubbed output is the one known trap to avoid.
- This is Operate mode: scanability and consistency outrank expression, but
  the brand still shows through in color, iconography, and motion detail.
- Reuse existing shared components (`KpiTile`, `Card`, `Badge`) before adding
  new ones; several dashboard patterns (stat tiles, progress bars) are
  currently hand-duplicated across pages and should consolidate, not multiply
  further.
- Respect the existing permission boundaries already enforced server-side
  (admin-only vs. broad-member-read) — the visual rebrand must not change who
  can see what.
