# Company Brain

Company Brain is an AI-native Organizational Intelligence Platform that transforms fragmented corporate data into a searchable, explainable, and evidence-backed knowledge graph. Instead of standard keyword or vector searches that search across siloed files, Company Brain models actual entities (People, Projects, Decisions, Risks, Tech, Repositories) and directional relationships that represent the operational reality of the organization.

---

## 1. Monorepo Repository Structure

The project is structured as a unified monorepo to ensure alignment across front-end layouts, API boundaries, infrastructure configurations, and prompt registries:

```
company-brain/
├── apps/
│   ├── web/                         # Next.js 15 + TypeScript Frontend
│   └── api/                         # Go Backend (Modular Monolith)
├── packages/
│   ├── db/                          # Shared Database connection pools
│   ├── types/                       # Shared Canonical Entity Type Definitions
│   └── config/                      # System configuration properties
├── docs/
│   ├── adr/                         # Architecture Decision Records
│   └── DEVELOPMENT.md               # Developer setup and onboarding guide
├── prompts/
│   ├── 00-master/                   # Core Global AI parameters
│   └── 04-ai/                       # LLM Structured Entity Extraction prompts
├── infra/
│   └── docker/                      # Docker Compose database stack (Postgres, Neo4j, Redis)
└── datasets/
    └── sample/                      # Sample corporate flat signal logs
```

---

## 2. Fast Track Local Startup

To boot the entire local infrastructure and verify health:

### 1. Boot Databases
```bash
pnpm infra:up
```
This spins up PostgreSQL, Neo4j, and Redis container environments in the background.

### 2. Configure Environment variables
Copy the template configuration file:
```bash
cp .env.example .env
```
Update any specific secrets or paths inside `.env`.

### 3. Start Backend API Gateway
```bash
pnpm dev:api
```
Run `curl http://localhost:8080/health` to verify that database driver connection handshakes are fully active.

### 4. Start Frontend Client
```bash
pnpm install
pnpm dev:web
```
Access the client-side workspace dashboard at `http://localhost:3000`.

---

## 3. Technology Stack & Frameworks

*   **Frontend**: Next.js 15 (App Router), React 19, TypeScript, Tailwind CSS, React Flow, Zustand.
*   **Backend**: Go 1.23+ with Chi Router.
*   **Databases**: PostgreSQL 17, Neo4j 5 Community Edition, Redis.
*   **AI Integration**: GLM API (OpenAI SDK abstraction wrapper).
*   **DevOps**: Docker Compose v2.
