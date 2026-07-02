# Company Brain — Architectural Decision Log

This document serves as the running engineering journal for the Company Brain project. All major technical, structural, and infrastructure decisions made from this point forward must be recorded here to ensure compliance, transparency, and post-hackathon auditability.

---

## 1. Decision Template

```markdown
### [DEC-00X]: [Short Decision Title]
* **Date**: YYYY-MM-DD
* **Status**: Proposed / Accepted / Rejected
* **Deciders**: Name (Role)
* **Context**: What is the problem we are solving, and what context surrounding this decision should be preserved?
* **Decision**: What did we decide to do?
* **Reason**: Why was this choice selected over others?
* **Alternatives Considered**: What did we evaluate and reject, and why?
* **Impact**: What are the consequences of this choice (scalability, complexity, technical debt)?
```

---

## 2. Active Decisions Log

### [DEC-001]: Adopting a Go Modular Monolith Architecture
* **Date**: 2026-07-02
* **Status**: Accepted
* **Deciders**: CEO, Co-Founder, PM, Lead Staff Engineer
* **Context**: To maximize velocity during the 7-day hackathon, we need to balance system modularity with deployment and operational simplicity.
* **Decision**: Build the backend as a single Go application with strictly separated packages representing internal domain services, rather than deploying independent microservices.
* **Reason**: Microservices introduce network latency, distributed logging challenges, and service synchronization overhead that would exhaust our limited build timeline.
* **Alternatives Considered**: Distributed microservices using Apache Kafka. Rejected due to deployment overhead.
* **Impact**: Faster development and one-command deployments. Code boundaries are enforced in Go via directory layouts (`internal/*`).

### [DEC-002]: Restricting Entity Resolution to Deterministic Rules
* **Date**: 2026-07-02
* **Status**: Accepted
* **Deciders**: CEO, Co-Founder, PM, Lead Staff Engineer
* **Context**: We need to merge corporate identities across Slack, GitHub, and email lists without introducing hallucinations.
* **Decision**: Restrict entity resolution to deterministic keys (Email, Slack ID, GitHub username, exact case-normalized name) for the hackathon MVP, and omit probabilistic vector-embedding resolution.
* **Reason**: Probabilistic resolution is highly prone to false merges at start-up scale and is slow to debug.
* **Alternatives Considered**: ML-based cosine similarity clustering. Rejected for MVP simplicity.
* **Impact**: Guarantees a reliable, predictable node network. Simplifies manual verification for judges.
