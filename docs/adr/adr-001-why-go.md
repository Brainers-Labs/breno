# ADR-001: Selection of Go for Backend Services

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: We need a backend programming language for the Company Brain MVP that provides high execution speed, low memory footprint, and native concurrency for document ingestion, parsing, and pipeline orchestration. The language must support rapid compilation and easy deployment to container environments like Docker and platforms like Railway/Render.

* **Decision**: Use **Go (Golang 1.26+)** for the backend API gateway and core internal pipeline services.

* **Rationale**:
  1. **Concurrency Model**: Go's native goroutines and channel primitives allow us to handle asynchronous processing tasks (e.g., parsing, entity extraction, graph mapping) concurrently inside a single application process without requiring complex thread pooling or message broker setups.
  2. **Performance**: Go compiles to a static binary with ultra-fast startup times (typically sub-10ms) and low memory usage, which fits within the budget constraints of Render/Railway.
  3. **Development Velocity**: Go's small language surface area and strict formatting (`gofmt`) reduce onboarding time and ensure consistent coding style across human developers and AI coding agents.
  4. **Driver Support**: Robust, officially supported SDKs are available in Go for our entire chosen stack: Postgres (`lib/pq` / `pgx`), Neo4j (official Cypher driver), and Redis.

* **Trade-offs & Alternatives**:
  * *Python*: Python is the industry standard for AI/LLM integration. However, Python suffers from interpreter startup lag, high memory usage, and global interpreter lock (GIL) challenges under concurrent processing pipelines. Go was selected to ensure a robust, high-performance runtime, wrapping the AI interactions over clean API calls (via standard HTTP requests matching OpenAI SDK structures).
  * *Node.js (TypeScript)*: TypeScript would allow shared code types between the Next.js frontend and backend. However, Node.js is single-threaded, and executing concurrent document-parsing operations under heavy ingestion loads can block the main event loop. Go offers better structural safety and native concurrent execution.
