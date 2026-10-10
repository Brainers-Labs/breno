# Breno AI Master Documentation

**Status:** Strategic and technical baseline  
**Date:** 20 September 2026  
**Product:** Breno AI  
**Tagline:** Intelligence that stays with you.

## Purpose

This documentation package consolidates the earlier Breno strategy, architecture work, the Cyndra/Hermes teardown, and the latest decision to make Breno one product that scales from solo use to teams and organizations.

The central product model is:

> **Solo:** Breno knows me.  
> **Team:** Breno knows our work.  
> **Organization:** Breno knows how the organization operates.

There is no separate Personal Breno and Enterprise Breno architecture. Collaboration is a natural scale-up of the same product.

## Core thesis

Breno AI is a persistent, governed context and intelligence layer that preserves important knowledge, understands relationships and history, and enables authorized AI agents to act on that context.

**Core loop:**

`KNOW → REMEMBER → UNDERSTAND → ACT → LEARN`

**Product loop:**

`Capture → Preserve → Understand → Connect → Act`

## The product layers

1. **Persistent Context Engine**
2. **Organizational and Personal Memory**
3. **Knowledge and relationship model**
4. **Agents**
5. **Skills**
6. **Workflows and routines**
7. **Tool and connector layer**
8. **Voice**
9. **Governance, permissions and approvals**
10. **Audit and provenance**
11. **Web control plane**
12. **Mobile human endpoint**

## Surface strategy

- **Web:** build, configure, manage, organize, analyze and monitor.
- **Mobile:** talk, capture, ask, approve, act and receive.
- **Backend:** one intelligence system and one permission-aware context model.

## Recommended implementation

- Core backend: **Go**
- Web: **TypeScript + Next.js**
- iOS: **Swift + SwiftUI**
- AI/data workers: **Python**
- Primary database: **PostgreSQL 18 + pgvector**
- Graph projection: **Neo4j when graph workloads justify it**
- Durable workflows: **Temporal**
- Connectors/auth: **Nango + MCP + selected native connectors**
- Realtime voice: **LiveKit Agents**
- Policy engine: **OPA**
- Observability: **OpenTelemetry**
- Containers: **Docker**
- Deployment: Kubernetes only when scale requires it; start simpler.

## Documentation map

| File | Purpose |
|---|---|
| 01_PRODUCT_STRATEGY | Product thesis, positioning and one-product model |
| 02_CONVERSATION_CASE_STUDY | Structured record of the attached Cyndra/Hermes and mobile discussions |
| 03_COMPETITIVE_ARCHITECTURE | Cyndra, Hermes, OpenClaw and Breno architecture |
| 04_SYSTEM_ARCHITECTURE | Production architecture |
| 05_TECHNOLOGY_SELECTION | Language, framework and infrastructure decisions |
| 06_CONTEXT_ENGINE | Context compiler and retrieval architecture |
| 07_MEMORY_AND_ONTOLOGY | Canonical memory model and ontology |
| 08_AGENTS_AND_GOVERNANCE | Agent, action, approval and policy model |
| 09_CONNECTORS_AND_MCP | Connector strategy, Nango, MCP and tool broker |
| 10_VOICE_WEB_MOBILE | Voice architecture and surface strategy |
| 11_SECURITY | Security, tenancy, permissions and audit |
| 12_MVP_AND_ROADMAP | MVP, V1, V2 and sequencing |
| 13_ENGINEERING_EXECUTION | Repository structure, development standards and team plan |
| 14_ADRS | Initial architecture decision records |
| 15_RESEARCH_AND_SOURCES | Current technical references and source notes |
| 16_GLOSSARY | Plain-English terminology |
| 17_EXECUTIVE_MASTER_BLUEPRINT | Single executive view of the company and product |

## Important discipline

This package separates:

- **documented facts**
- **recommended architecture**
- **hypotheses requiring validation**
- **future vision**

Do not treat future architecture as shipped functionality.
