# Breno Architecture Decision Records

## ADR-001: Go for core backend

**Decision:** Use Go for the core product backend.

**Reason:** Strong concurrency, simple deployment, good performance and predictable operational characteristics.

**Tradeoff:** AI ecosystem is richer in Python.

**Mitigation:** Keep AI extraction/evaluation workloads in Python behind explicit service boundaries.

---

## ADR-002: PostgreSQL as source of truth

**Decision:** PostgreSQL 18 is the canonical data store.

**Reason:** Transactions, relational integrity, mature security, JSON support and operational maturity.

**Tradeoff:** Graph traversal is not its strongest use case.

**Mitigation:** Add Neo4j as a projection only when graph workloads justify it.

---

## ADR-003: pgvector before a separate vector database

**Decision:** Use pgvector initially.

**Reason:** Vectors remain governed by the same tenant and relational constraints as source data.

**Tradeoff:** Dedicated vector databases may outperform it at certain extreme workloads.

**Mitigation:** Keep retrieval behind an abstraction so a specialized engine can be introduced later.

---

## ADR-004: Nango + MCP connector strategy

**Decision:** Use Nango for broad connector/auth coverage, MCP for interoperability, and native connectors for strategic systems.

**Reason:** Avoid building hundreds of integrations manually while retaining architectural control.

**Tradeoff:** External dependency and connector behavior.

**Mitigation:** Store canonical Breno data independently and maintain a native connector path.

---

## ADR-005: Temporal for durable workflows

**Decision:** Use Temporal for long-running workflows.

**Reason:** Durable execution, retries, timers, state and failure recovery.

**Tradeoff:** Additional infrastructure.

**Mitigation:** Introduce it when workflows become durable business processes, not for every simple request.

---

## ADR-006: SwiftUI for iOS

**Decision:** Use SwiftUI and Swift.

**Reason:** Breno's mobile product is voice-first and needs deep native platform integration.

**Tradeoff:** Separate iOS codebase from web.

**Mitigation:** Share API contracts, domain models where practical, and product behavior specifications.

---

## ADR-007: LiveKit for realtime voice

**Decision:** Use LiveKit as the realtime transport and agent layer.

**Reason:** Open-source realtime infrastructure, WebRTC, agent framework and provider flexibility.

**Tradeoff:** Additional realtime infrastructure.

**Mitigation:** Keep the Breno voice protocol separate from LiveKit-specific internals.

---

## ADR-008: Policy outside the model

**Decision:** Authorization and approval decisions are deterministic policy operations.

**Reason:** LLMs are not authorization systems.

**Tradeoff:** More engineering.

**Mitigation:** Centralize reusable policy logic and expose clear decision APIs.

---

## ADR-009: One product

**Decision:** Do not create separate Personal and Enterprise products.

**Reason:** Shared context, agents, integrations and permissions naturally scale from individual to team to organization.

**Tradeoff:** Product UX must handle different complexity levels.

**Mitigation:** progressive disclosure and role-aware surfaces.

---

## ADR-010: Mobile as human endpoint

**Decision:** Mobile is not a miniature enterprise dashboard.

**Reason:** The strongest mobile use cases are voice, capture, attention and approval.

**Tradeoff:** Some administrative tasks remain web-only.

**Mitigation:** clear handoff to web control plane.
