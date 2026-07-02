# ADR-006: Selection of a Modular Monolith Architecture for Backend Services

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: The Company Brain system requires multiple logical capabilities: ingestion, parsing, entity extraction, entity resolution, graph serialization, search, and GraphRAG reasoning. For production, deploying these as separate, independently scalable microservices or event-driven serverless workers is desirable. However, for a 7-day hackathon, managing multiple microservice repositories, deployment pipelines, networks, and communication protocols (gRPC/Kafka) adds massive overhead.

* **Decision**: Adopt a **Modular Monolith** architecture for the Go backend (`apps/api`).

* **Rationale**:
  1. **Deployment Simplicity**: The entire backend compiles into a single, static Go binary that can be deployed to a container or platform (Railway/Render) with one command.
  2. **Zero Communication Overhead**: Internal services communicate using standard Go interfaces and function calls. This eliminates network latency, serialization overhead (JSON/gRPC), and the need for a distributed message broker (like Kafka) or container mesh.
  3. **Refactoring Flexibility**: Keeping code in a single Go module allows us to refactor boundaries, modify schemas, and adjust internal structures instantly without coordinating changes across multiple services.
  4. **Strict Architectural Isolation**: We will enforce strict directory separation inside the project (`internal/upload`, `internal/extraction`, etc.). Presentation handlers must only talk to application services, which then delegate to domain services, protecting system architecture.
  5. **Background Jobs via Channels**: Asynchronous processing pipeline stages (e.g., executing extraction after upload) will run in background worker loops orchestrated via native Go channels and goroutines, providing a simple yet robust queue.

* **Trade-offs & Alternatives**:
  * *Microservices with Kafka*: A distributed system with Kafka was considered. This was rejected because the operational complexity of managing Kafka topics, partition keys, schema registries, and microservice deployments would exhaust our 7-day hackathon timeline. We trade off microservice scaling independence for maximum velocity.
  * *Single-Script (Unstructured Monolith)*: An unstructured codebase where handlers talk directly to Postgres/Neo4j was evaluated. While fast to write, it results in tight coupling that leads to regressions and prevents AI coding tools from safely generating code in isolation. The modular monolith combines fast development with clean, decoupled structures.
