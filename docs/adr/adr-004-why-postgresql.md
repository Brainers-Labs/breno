# ADR-004: Selection of PostgreSQL as Relational Index and Evidence Store

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: Company Brain requires a highly reliable, ACID-compliant relational database to store raw document metadata, trace processing pipeline logs, index evidence text snippets, and map credentials and configuration parameters. The database must act as the ultimate ground-truth repository for inline source evidence.

* **Decision**: Use **PostgreSQL 17** as the relational index and evidence store.

* **Rationale**:
  1. **Relational Ingestion Tracking**: Managing a document state machine (`queued` -> `parsing` -> `extracted` -> `synchronizedReady`) is naturally modeled using a relational model with strict constraints.
  2. **ACID Properties**: Ensures that transactional records, background pipeline updates, and processing logs are written reliably with strict audit guarantees.
  3. **Text Formatting & Indexing**: Postgres has mature, high-performance support for text types and indexing, which is ideal for storing raw text snippets and extracting exact matching strings via unique ID indexes.
  4. **Production Standard**: PostgreSQL is the standard database choice for enterprise SaaS backend infrastructures, ensuring that the MVP code path is production-ready.

* **Trade-offs & Alternatives**:
  * *SQLite*: SQLite is simple and doesn't require a running container. However, SQLite lacks native support for concurrent write connections (blocking the API during background processing writes) and lacks the rich JSON type operations, transactions, and robust connection drivers required for our Go multi-service architecture.
  * *NoSQL (MongoDB)*: Storing unstructured documents in MongoDB was evaluated. However, audit records and evidence mapping are highly structured, relational queries (e.g. joining evidence records to original document names). MongoDB would introduce additional join logic in application code, which PostgreSQL handles natively.
