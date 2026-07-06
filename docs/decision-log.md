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

### [DEC-003]: Removing the Embedded `graphify` Gitlink
* **Date**: 2026-07-06
* **Status**: Accepted
* **Deciders**: CTO, Founder
* **Context**: The third-party OSS project Graphify-Labs/graphify was cloned into the repo root and committed as a bare gitlink (mode 160000) with no `.gitmodules` entry. Fresh clones received an empty, unresolvable directory, breaking reproducibility for CI, judges, and collaborators. A codebase-wide search found zero references to it from our Go/TypeScript code.
* **Decision**: Remove the gitlink from the index and gitignore the local working copy. The local clone remains on disk for exploration but is not part of the repository.
* **Reason**: It is unused by BrainOS; our knowledge-graph stack is the in-house Go + Neo4j implementation. Keeping an unreferenced third-party repo embedded in ours adds licensing ambiguity and clone breakage for no value.
* **Alternatives Considered**: Proper git submodule pinned to upstream. Rejected because nothing consumes it.
* **Impact**: `git clone` now produces a complete, working tree. If graphify is ever adopted, it must come back as a declared submodule or vendored dependency with attribution.

### [DEC-004]: Rate-Limiter Failure Modes — Fail Closed Pre-Auth, Fail Open Post-Auth
* **Date**: 2026-07-06
* **Status**: Accepted
* **Deciders**: CTO, Founder
* **Context**: The original limiter only applied to authenticated requests (login brute force was unlimited), reset its expiry window on every request, and silently allowed all traffic when Redis errored.
* **Decision**: Two middlewares with explicit failure modes. `LimitAuth` (per-IP, on login/refresh/webhooks) fails CLOSED — if Redis is unavailable, anonymous traffic gets 503. `Limit` (per-user/org/endpoint, on authenticated routes) fails OPEN with a logged warning. Counters use an atomic Lua INCR+PEXPIRE-on-first script.
* **Reason**: Credential endpoints are the brute-force target; refusing them during a Redis outage is the safer trade. Authenticated read traffic failing because the limiter is down would be a self-inflicted outage.
* **Alternatives Considered**: Fail-closed everywhere (rejected: turns Redis into a global single point of failure); in-memory fallback limiter (deferred: not shared across replicas).
* **Impact**: Login brute force is bounded at 10 attempts/min/IP. Redis outage degrades logins but not active sessions.
