# Development Manual — Company Brain

This document serves as the onboarding portal and technical manual for developers on the **Company Brain** project.

---

## 1. Prerequisites

Ensure the following tools are installed locally:
*   **Go 1.23+**
*   **Node.js v20+** and **pnpm** package manager
*   **Docker Desktop** (daemon must be running)

---

## 2. Infrastructure Setup & Local Execution

### Copy Environment Template
Before booting services, copy the environment template file:
```bash
cp .env.example .env
```

### Steps to Spin Up the Entire Local Stack
You can boot all containers (Postgres, Neo4j, Redis, Go Backend, and Frontend) in the background with a single command from the monorepo root:
```bash
make up
```
Alternatively, run the raw command:
```bash
docker compose up -d
```

### Services Mapping & Ports
*   **Frontend UI**: `http://localhost:3000` (Next.js 15 dev portal)
*   **Backend Go API**: `http://localhost:8080` (API gateway monolith)
*   **PostgreSQL 17 Database**: `localhost:5432` (relational index)
*   **Neo4j Graph Database**: `localhost:7474` (HTTP Browser console) / `localhost:7687` (Bolt driver port)
*   **Redis Cache**: `localhost:6379` (in-memory caching)

---

## 3. Operations & Lifecycle

### Shut Down Container Stack
```bash
make down
```

### View Live Logs
To watch live streamed logs for all containers or a specific container:
```bash
# Follow all
make logs

# Follow backend logs
docker compose logs -f backend
```

### Resetting Database States
To drop all database volumes and clear local Next/Go build caches:
```bash
make clean
```

---

## 4. Backend Architecture Guide

### Architecture Overview
The backend is structured as a **Modular Monolith** applying **Clean Architecture** patterns. It decouples core business logic from databases and frameworks using a layered architecture:

```
┌─────────────────────────────────────────────────────────┐
│                    PRESENTATION LAYER                   │
│          HTTP Handlers, Chi Router, Middleware          │
└────────────────────────────┬────────────────────────────┘
                             │
┌────────────────────────────▼────────────────────────────┐
│                    APPLICATION LAYER                    │
│      Use Case Orchestrators, Service Coordinators       │
└────────────────────────────┬────────────────────────────┘
                             │
┌────────────────────────────▼────────────────────────────┐
│                       DOMAIN LAYER                      │
│        Entities, Value Objects, Domain Interfaces       │
└─────────────────────────────────────────────────────────┘
                             ▲
┌────────────────────────────┴────────────────────────────┐
│                   INFRASTRUCTURE LAYER                  │
│     DB connections (Postgres, Neo4j, Redis), Loggers    │
└─────────────────────────────────────────────────────────┘
```

### Package Responsibilities
*   `cmd/server/main.go`: Entrypoint bootstrapping execution.
*   `internal/bootstrap/`: Boots configuration, DI container, and manages graceful shutdowns.
*   `internal/config/`: Reads and validates environment variables.
*   `internal/logger/`: Structured JSON logging using slog.
*   `internal/middleware/`: Attaches RequestID, logging, CORS, recovery, timeout, and security headers.
*   `internal/health/`: Exposes connection status.
*   `internal/shared/response/` & `internal/shared/errors/`: Standardized JSON formats and custom errors.

---

## 5. Frontend Architecture Guide

### Architecture Overview
The frontend is built on **Next.js 15 (App Router)** and **React 19**, styled using **Tailwind CSS**. It follows a component-driven, feature-oriented structure leveraging centralized design tokens:

```
┌──────────────────────────────────────────────────────────┐
│                    PRESENTATION LAYER                    │
│        Page Routes, Dashboard layouts, Sidebars          │
└────────────────────────────┬─────────────────────────────┘
                             │
┌────────────────────────────▼─────────────────────────────┐
│                     COMPONENT LAYER                      │
│     Reusable UI Primitives (Button, Card, Input, Badge)  │
└────────────────────────────┬─────────────────────────────┘
                             │
┌────────────────────────────▼─────────────────────────────┐
│                      SERVICES LAYER                      │
│           apiClient, Fetch Wrappers, Context Providers   │
└──────────────────────────────────────────────────────────┘
```

### Folder Responsibilities
*   `apps/web/app/`: File-system routing using route groups `(dashboard)/*` to organize subpages without modifying public paths.
*   `apps/web/components/ui/`: Atomic, reusable UI design primitives (Buttons, Cards, Inputs, Badges, Tooltips, Toasts, Skeletons, EmptyStates).
*   `apps/web/components/layout/`: Layout structures (Dashboard-layout wrapper, Header bar, Navigation sidebars, footers).
*   `apps/web/store/`: Context state providers (UI Context managing sidebar toggles and toast arrays).
*   `apps/web/lib/api/`: Universal API client (`apiClient`) with automatic verification headers and error boundaries.

### Design Tokens
Our styling system is managed centrally inside `tailwind.config.ts` and `app/globals.css`:
*   **Colors**: Pinned brand variables (`primary: #2563EB`, `accent: #7C3AED`, `background: #F8FAFC`, `surface: #FFFFFF`).
*   **Border Radius**: Centralized curvature settings (`lg: 20px`, `md: 16px`, `btn: 14px`).
*   **Spacing**: 4px layout grid (`grid1: 4px`, `grid2: 8px`, `grid4: 16px`).
*   **Typography Utilities**: Available globally:
    *   `.text-display`: Display headings.
    *   `.text-heading`: Screen headers.
    *   `.text-subheading`: Panel headers.
    *   `.text-body`: Standard text.
    *   `.text-caption`: Small label captions.
    *   `.text-code`: Monospace syntax highlighting.

### State Management & Toast Operations
Global UI changes are kept lightweight inside `store/ui-context.tsx`:
```typescript
const { showToast } = useUI();
showToast("success", "Ingestion completed successfully!");
```
The state provider renders a fixed notification list overlay (`fixed bottom-6 right-6 z-toast`) that automatically dispatches checks, mounts toast components, and auto-dismisses after 4 seconds.

---

## 6. Persistence & Database Strategy

### Soft Delete Strategy
To preserve organizational history and maintain strict citation links for evidence-backed AI queries, we enforce a selective soft delete strategy:
*   **Soft Deleted Tables (`deleted_at IS NULL` indices)**:
    *   `organizations`, `users`, `knowledge_sources`, `documents`, `evidence`.
    *   **Rationale**: Deleting a document or evidence node must not break existing AI response citation hashes. By soft-deleting, we retain the record under a `deleted_at` timestamp flag and exclude it from active RAG queries, while preserving integrity audit checks.
*   **Hard Deleted Tables**:
    *   `processing_jobs`, `audit_logs`, `system_configuration`.
    *   **Rationale**: Job logs and audit trails require physical state deletions or cleanups on task resets. Configurations are directly replaced or overwritten.

### Repository Registry and Dependency Injection
Rather than injecting repositories individually, we consolidate all repository adapters into a unified `repositories.Registry` struct inside `internal/bootstrap/container.go`. This minimizes DI constructor signatures across domain service layers and simplifies backend bootstrap flows.
