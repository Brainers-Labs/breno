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
*   `internal/bootstrap/`: Boots configuration, wire-up dependencies injection container, registers routing, and traps termination signals for graceful shutdowns.
*   `internal/config/`: Reads and validates strongly-typed configurations from `.env` on startup.
*   `internal/logger/`: Structured logging utilizing standard library `log/slog` outputting JSON.
*   `internal/middleware/`: Attaches RequestID, logs durations, resolves CORS, recovers from panics, enforces timeouts, and injects security headers.
*   `internal/health/`: Exposes status of the application and validates database/caching layer connectivity.
*   `pkg/response/`: Formats success and error JSON envelopes systematically.
*   `pkg/errors/`: Custom error framework mapping codes, stack contexts, and HTTP codes.

### Dependency Injection Flow
We use **explicit constructor injection** inside `/internal/bootstrap/container.go`. Dependencies are initialized in topological order (Config -> Logger -> Databases Pools -> Interfaces/HTTP) and passed down explicitly without global variables:

```
  LoadConfig()
       │
       ▼
  InitLogger()
       │
       ▼
  NewContainer() ──> sql.Open() [PostgreSQL pool]
       │
       ▼
  NewHealthHandler(container.DB, ...)
       │
       ▼
  chi.NewRouter() ──> Mount Middleware & Health routes
```

### Middleware Execution Order
HTTP requests flow through middlewares sequentially in this exact order:
1.  **RequestID**: Generates unique tracing keys and attaches to contexts.
2.  **CORS**: Registers cors properties.
3.  **SecurityHeaders**: Injects frame barriers and content protections.
4.  **RequestLogger**: Starts timer and logs latency.
5.  **Recovery**: Catches panics and prevents crashes.
6.  **Timeout**: Rejects requests exceeding 30 seconds.
7.  **ContentJSON**: Forces response headers to `application/json`.

### Error Handling Philosophy
All layer-specific errors are converted into `errors.AppError` values encapsulating:
*   A unique string code (e.g. `RESOURCE_NOT_FOUND`).
*   A user-facing plain description message.
*   An HTTP status mapping.
*   An internal wrapped error for root cause diagnostics.
Handlers translate these objects directly using the `response.Error` envelope structure.
