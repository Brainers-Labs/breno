# ADR-008: Selection of Development Infrastructure & Orchestration Layout

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: We need to establish a local runtime environment for PostgreSQL, Neo4j, Redis, Go, and Next.js that matches staging/production targets. It must prevent environmental configuration drift across developer pods and boot with a single command.

* **Decision**: Adopt **Docker Compose v2** at the repository root managing the database container stack, coupled with a Go Modular Monolith backend and a Next.js frontend UI space.

* **Rationale**:
  1. **Why Docker Compose**: Guarantees predictability. Every database starts with exact pinned versions, environment structures, and configurations.
  2. **Why Named Volumes**: Persists PostgreSQL schemas, Neo4j graphs, and Redis states across container restarts, preventing data loss during build adjustments.
  3. **Why Single Bridge Network**: Restricts communication boundaries. Prevents containers from assuming `localhost` access, forcing connections over service-name aliases (e.g. `cb-postgres:5432`).
  4. **Why Environment-Based Configuration**: Separates configuration from source code. All endpoints, credentials, port allocations, and logs parameters load from `.env`, enabling smooth staging/production overrides.
  5. **Why Modular Monolith instead of Microservices**: Consolidates business domains into a single Go application context. Bypasses distributed messaging (like Kafka) and network coordination overhead to optimize hackathon velocity.

* **Future Migration Path (Kubernetes)**:
  For production SaaS scaling, the monorepo packages will evolve:
  *   **Kubernetes (EKS/GKE)**: Helm charts will deploy the services in isolated namespaces.
  *   **Microservice Extraction**: Go internal services (e.g., Ingestion, Extraction) will be extracted into independent deployments reading from Kafka queues.
  *   **Cloud Datastores**: Local Docker database containers will migrate to enterprise managed clusters (e.g., AWS RDS for Postgres, Neo4j AuraDB, Redis ElastiCache) using the same environment variable mappings.
