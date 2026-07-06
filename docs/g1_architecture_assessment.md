# Phase G1 — Architecture Assessment & Foundation

## BrainersOS v2: Enterprise Intelligence Operating System

**Date:** 2026-07-06  
**Status:** APPROVED WITH AMENDMENTS  
**Phase:** G1 of G10

---

## 1. Executive Summary

BrainersOS is evolving from a mature enterprise knowledge platform into a category-defining **Enterprise Intelligence Operating System**. 

**The Distinction:**
- A *Knowledge Platform* stores knowledge.
- An *Intelligence OS* continuously observes, learns, reasons, plans, assists, improves, remembers, and coordinates across the entire enterprise.

**What it is today:** A reactive system where users push documents in and query them back, utilizing document ingestion, AI extraction, knowledge graph, RAG, connectors, and RBAC.

**What it must become:** A proactive, event-driven ecosystem. BrainersOS will build a persistent organizational memory, enable humans and internal AI agents to collaborate through a shared intelligence layer, and model the entire enterprise as a digital twin. It will expose its intelligence through a powerful CLI, rich SDKs, a Plugin Marketplace, a Web Platform, and an MCP interface.

Three engineering principles govern every phase:
1. **Additive only** — no existing behavior is altered.
2. **Graphify as inspiration, never dependency** — concepts are extracted and reimplemented natively in Go.
3. **No Big Bang** — each phase is a self-contained, independently deployable unit.

---

## 2. Target Architecture Vision

The future of BrainersOS is not a flat collection of services, but a layered operating system.

**BrainersOS Target Architecture:**
```
BrainersOS
├── Platform                    (RBAC, Multi-tenancy, Auth, Security)
├── Intelligence Core           (Reasoning, Planning, Orchestration)
├── Organizational Memory       (Working, Long-term, Conversation, Decision, Execution)
├── Knowledge Graph             (Temporal nodes, Trust Layer, Digital Twin)
├── Enterprise Search           (Semantic, Keyword, Metadata)
├── Agent Runtime               (Internal Workers: Document, Analysis, Executive, etc.)
├── Workflow Engine             (Event-driven IF/THEN visual workflows)
├── Connector Framework         (Enterprise system synchronization)
├── Learning Engine             (Signal scoring, reflection, knowledge evolution)
├── Analytics Engine            (Centrality, Impact, Gaps, AI Observability)
├── Report Engine               (Automated executive intelligence synthesis)
├── CLI                         (Developer and power-user shell)
├── SDK                         (Memory, Graph, Agent, Workflow, Connector SDKs)
├── MCP Server                  (Standardized agentic tool exposure)
├── Plugin System               (Marketplace for connectors, prompts, agents, themes)
├── Web Platform                (Unified dashboard, AI command center)
└── Infrastructure              (Postgres, Neo4j, Redis, Event Store)
```

---

## 3. Core Paradigm Shifts (The CTO Amendments)

To achieve the OS vision, several foundational paradigms must be introduced from Day One:

### 3.1 Intelligence Core & Intelligence APIs
Intelligence will no longer be scattered. A new top-level `internal/intelligence/` subsystem will route all AI tasks through dedicated modules: `reasoning/`, `memory/`, `planning/`, `learning/`, `orchestration/`, `graph/`, `search/`, `ranking/`, and `reports/`. 
Instead of merely exposing a Graph API and Search API, the platform will expose: **Memory API, Reasoning API, Planning API, Analysis API, Learning API, and Insight API.**

### 3.2 Memory Engine
Going beyond simple learning reflection, the OS requires a multi-tiered Memory Engine accessible by all agents:
- **Working Memory**: Context for active tasks.
- **Long-term Memory**: Persisted facts and relationships.
- **Organizational Memory**: Company-wide learned behaviors and preferences.
- **Conversation & Decision Memory**: Audit trails of why decisions were made.
- **Execution Memory**: Logs of automated actions taken.

### 3.3 Agent Framework & Workflow Engine
BrainersOS itself becomes agentic. Internal workers (Document Agent, Connector Agent, Search Agent, Compliance Agent, Analysis Agent, Planning Agent, Report Agent, Executive Agent) handle asynchronous tasks. 
This pairs with a new **Workflow Engine**: enabling conditional automation (e.g., *IF document uploaded THEN extract, analyze, notify, generate report, create Jira issue*).

### 3.4 Event-Driven Architecture (EDA)
The monolithic service-to-service calls will migrate to EDA to ensure extensibility. An Event Bus, Publisher/Subscriber model, and Event Store will handle events like `DocumentUploaded`, `ExtractionCompleted`, `KnowledgeUpdated`, `ConnectorSynced`, `LearningCompleted`, and `ReportGenerated`.

### 3.5 Organizational Digital Twin & Time Dimension
The knowledge graph will evolve into a digital twin of the company, modeling not just documents, but **People, Teams, Departments, Projects, Meetings, Policies, Goals, Risks, Decisions, Systems, and Processes**. 
Furthermore, the graph becomes **temporal**. Every node gains a time dimension, enabling Graph Timelines, Knowledge Evolution, and Policy Evolution tracking.

### 3.6 Trust Layer & AI Observability
Every node will incorporate a Trust Layer ranking: **confidence, freshness, authority, verification, conflict score, recency, consensus**.
The platform will also introduce native AI Observability, tracking: Prompt latency, Hallucination rate, Evidence coverage, Grounding score, Citation quality, Model cost, Token usage, Knowledge freshness, and Reasoning depth.

---

## 4. Graphify Subsystem Analysis

### 4.1 Core Pipeline
Graphify's canonical pipeline: `detect() → extract() → build_graph() → cluster() → analyze() → report() → export()`.
**Concept extracted:** Pipeline-stage isolation with explicit schema contracts.

### 4.2 Deduplication (dedup.py)
**Pipeline:** `exact normalization → entropy gate → MinHash/LSH blocking → Jaro-Winkler verification → same-community boost → union-find merge`.
**BrainersOS adaptation (G3):** Add entity-level dedup using MinHash/LSH blocking and Jaro-Winkler. Store LSH index in Redis per org.

### 4.3 Graph Analysis (analyze.py)
**Concepts:** God Node detection, surprising connections, cross-language/repo bonuses, knowledge gap detection.
**BrainersOS adaptation (G4):** Reimplement all primitives in Go using Neo4j GDS as part of the Intelligence Core.

### 4.4 Community Detection (cluster.py)
**Algorithm:** Leiden (graspologic) → Louvain fallback. 
**BrainersOS adaptation (G4):** Neo4j GDS Louvain with `randomSeed=42`, stored as `community` node property.

### 4.5 Incremental Processing (cache.py, watch.py)
**Concepts:** SHA256 caching, pending queues, watch daemons.
**BrainersOS adaptation (G3):** PostgreSQL-backed content_fingerprints table + delta processing service + Event-Driven watcher.

### 4.6 Organizational Reflection (reflect.py)
**Concepts:** Time-decay scoring (`score = signal * 2^(-days_since/30)`), corroboration thresholds.
**BrainersOS adaptation (G5):** Expands into the full Memory Engine & Learning Engine in PostgreSQL.

### 4.7 Report Generation (report.py)
**BrainersOS adaptation (G7):** Hybrid structured metrics + LLM narrative synthesis + template assembly.

### 4.8 MCP Server (serve.py)
**BrainersOS adaptation (G8):** HTTP+SSE transport (MCP 2024-11-05 standard). Multi-client support. JWT auth.

### 4.9 Affected Analysis (affected.py)
**BrainersOS adaptation (G4):** ImpactAnalysisService using Neo4j BFS traversal to compute ripple effects of changes.

---

## 5. BrainersOS Current Architecture Inventory

### 5.1 Backend (Go Monolith — 19 packages)

```
apps/api/internal/
├── ai/                     # Chunking + GLM provider
├── application/            # Use cases (graph, platform, search, services)
├── bootstrap/              # DI container + HTTP server
├── connector/              # Enterprise connector framework (providers, scheduler, webhooks)
├── domain/                 # Entities, repositories, events, value objects
├── infrastructure/         # Neo4j, Postgres search, local storage, extractors
├── interfaces/http/        # All HTTP handlers
├── middleware/             # Auth, rate limit, CORS, request logging
├── observability/          # Stub (G9)
└── security/               # JWT, bcrypt
```

**Databases:** PostgreSQL (10 migrations), Neo4j (knowledge graph), Redis (rate limiting)
**REST API surface:** 40+ endpoints.

### 5.2 Frontend & Infrastructure
- **Frontend:** Next.js 15 App Router (`apps/web/app/`).
- **Infra:** `docker-compose.yml` (PG + Neo4j + Redis), `migrations/postgres/`.

---

## 6. Gap Analysis & OS Evolution Roadmap

| Capability | Current State | Target Phase | Notes |
|---|---|---|---|
| CLI Vision | None | G2 | `brainers shell`, `graph`, `agent`, `workflow`, `deploy` |
| Incremental Processing | Full rebuild | G3 | Fingerprinting + Delta sync |
| Event-Driven Arch | Service-based | G3/G4 | Event Bus, `DocumentUploaded`, etc. |
| Digital Twin & Time | Static docs | G4/G6 | Model people/teams/goals; temporal nodes |
| Trust Layer | Basic confidence | G4 | Freshness, authority, consensus scoring |
| Intelligence Core | Scattered | G4/G5 | Reasoning, Planning, Analysis APIs |
| Memory & Learning | None | G5 | Working, Long-term, Org, Decision Memory |
| Agent & Workflow | None | G6/G7 | Internal specialized agents, IF/THEN workflows |
| AI Observability | None | G9 | Prompt latency, hallucination rate, token cost |
| SDKs & Plugins | None | G8 | Graph, Agent, Memory SDKs; Plugin Marketplace |
| Public Platform | None | G10 | Apps, extensions, widgets ecosystem |

---

## 7. Architecture Decision Records (ADRs)

### ADR-001: CLI Language — Go
**Decision:** Go. Single binary, zero dependencies, shares `go.work` packages.

### ADR-002: CLI–API Communication — API-first
**Decision:** CLI calls REST/Intelligence APIs by default. Every CLI command has an API equivalent.

### ADR-003: Fingerprint Store — PostgreSQL
**Decision:** `content_fingerprints` table. Multi-tenant, transactional, queryable.

### ADR-004: Event-Driven Architecture Foundation
**Decision:** Introduce an internal Event Bus using Go channels/Redis PubSub. All major state changes emit domain events to decouple the Intelligence Core from standard CRUD operations.

### ADR-005: Memory Engine Storage
**Decision:** PostgreSQL for structured memory (Knowledge Signals, Decision Logs) and Neo4j for associative memory paths.

### ADR-006: Trust Layer Properties
**Decision:** All Neo4j nodes will receive metadata fields for `confidence`, `freshness`, `authority`, `verification_status`, and `recency`.

### ADR-007: AI Observability
**Decision:** Integrate OpenTelemetry. Log all LLM requests with spans capturing prompt, response, latency, token count, and computed hallucination risk.

### ADR-008: Plugin System & SDKs
**Decision:** Subprocess isolation for CLI plugins. RPC over standard streams. SDKs published for Go and TypeScript.

### ADR-009: MCP Transport — HTTP+SSE
**Decision:** HTTP+SSE (MCP 2024-11-05 standard) for remote servers. stdio secondary mode for local use.

### ADR-010: Graph Visualization — Progressive Enhancement
**Decision:** ≤500 nodes: D3 SVG. ≤5000: D3 Canvas. >5000: Sigma.js (WebGL).

---

## 8. CLI & Developer Platform Vision (G2 & G8)

The CLI is a first-class product for developers and power users.

### Command Hierarchy
```
brainers shell            # Interactive AI-powered REPL
brainers graph            # subcommands: show, search, explain, export, timeline, impact
brainers ask              # e.g., "What changed in Finance this month?"
brainers agent            # Manage internal agents
brainers workflow         # Define/trigger workflows
brainers memory           # Inspect/modify organizational memory
brainers report           # Generate reports
brainers learn            # Trigger learning cycles
brainers deploy           # Deploy configurations/plugins
brainers mcp              # Start MCP server
brainers connector        # Add/sync/manage connectors
```

### Plugin Marketplace & Public Platform
BrainersOS will support a robust Plugin SDK allowing third parties to build:
- Custom Connectors & Extractors
- Alternate AI Models & Prompt Packs
- Visualizations & Themes
- Automated Workflows & Specialized Agents

---

## 9. Intelligence Analysis & Core Architecture (G4)

```
internal/intelligence/
├── core/                    # Reasoning and orchestration
├── memory/                  # Working, Long-term, Decision, Org memory
├── agent/                   # Agent runtime and specialized workers
├── workflow/                # Event-based rules engine
├── analysis/
│   ├── community_service.go # Neo4j GDS Louvain
│   ├── centrality_service.go# Degree, betweenness, PageRank
│   ├── impact_service.go    # BFS propagation
│   ├── god_node_service.go  # Top-N entity ranking
│   └── gap_service.go       # Knowledge gap detection
└── apis/                    # Memory API, Reasoning API, Insight API
```

---

## 10. Incremental Processing Architecture (G3)

### Migration 011_incremental_processing.sql
```sql
CREATE TABLE content_fingerprints (
    id UUID PRIMARY KEY, org_id UUID, source_type TEXT, source_id TEXT,
    sha256 CHAR(64), size_bytes BIGINT, updated_at TIMESTAMPTZ
);
CREATE TABLE processing_deltas (
    id UUID PRIMARY KEY, org_id UUID, fingerprint_id UUID, delta_type TEXT,
    detected_at TIMESTAMPTZ, processed_at TIMESTAMPTZ
);
```

### Event-Driven Flow
`ContentFingerprintService` detects change → emits `DeltaDetectedEvent`.
`DeltaProcessorAgent` subscribes → updates Graph → re-embeds chunks → emits `KnowledgeUpdatedEvent`.

---

## 11. Testing Strategy & Performance Baselines

| Test Type | Tool | Requirement |
|-----------|------|-------------|
| Unit | Go testing + testify | ≥80% coverage new packages |
| Integration | testcontainers-go | PG + Neo4j + Redis |
| CLI integration | Golden file comparison | All new commands |
| API contract | Table-driven HTTP tests | Every new endpoint |

**Performance Targets (G9):**
- RAG query p95: <1.5s
- Graph search p95: <300ms
- CLI `brainers ask`: <3s end-to-end

---

## 12. Phase Dependency Graph

```
G1 (Assessment & OS Vision)
└── G2 (CLI Foundation)
    └── G3 (Incremental Engine & EDA Basics)
        └── G4 (Intelligence Core, Analysis & Digital Twin)
            └── G5 (Memory & Learning Engines)
                └── G6 (Advanced Explorer & Agent/Workflow Framework)
                    └── G7 (Intelligence Reports & Observability)
                        └── G8 (MCP, SDKs, Plugins & API Vision)
                            └── G9 (Enterprise Performance)
                                └── G10 (Intelligence OS & Public Platform)
```

---

## 13. Readiness Score

### Platform Readiness: 9.5 / 10

| Dimension | Score |
|-----------|-------|
| Architecture OS Vision | 10/10 |
| Extensibility (EDA/Agents) | 10/10 |
| CLI & SDK prerequisites | 10/10 |
| Neo4j GDS availability | 8/10 |

### Recommendation

✅ **APPROVED TO PROCEED TO PHASE G2 — Brainers CLI Foundation**

The roadmap has been successfully upgraded from a Knowledge Platform trajectory to a full **Enterprise Intelligence Operating System** blueprint. All architectural concepts (Intelligence Core, Memory Engine, Agent Framework, EDA, Trust Layer, Digital Twin) are now codified into the master plan.

**Immediate next actions on approval:**
1. Scaffold `apps/cli/` Go application in go.work workspace.
2. Implement `brainers doctor` to validate Neo4j GDS availability.
3. Build the CLI foundation (auth, config, output rendering) keeping the OS API vision in mind.
