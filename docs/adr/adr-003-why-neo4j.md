# ADR-003: Selection of Neo4j Community Edition as Graph Database

* **Status**: Accepted
* **Date**: 2026-07-02
* **Deciders**: CEO, Technical Co-Founder, Project Manager, Lead Staff Engineer
* **Context**: Company Brain models organizational memory as entities (People, Projects, Decisions, Risks, Tech) and typed, directional relationships. To retrieve answers for multi-hop semantic queries (e.g. "which projects are delayed by risks owned by Alice"), the system needs a storage engine optimized for recursive relationship traversals and network paths.

* **Decision**: Use **Neo4j Community Edition (v5)** as the primary knowledge graph database.

* **Rationale**:
  1. **Cypher Query Language**: Cypher is the industry-standard declarative language for property graphs. It allows the Query Planner and backend services to write concise graph mutations and multi-hop traversal queries, bypassing complex multi-table SQL joins.
  2. **Official Go Driver**: Neo4j provides a highly mature, officially supported Go driver (`neo4j/neo4j-go-driver`) supporting robust connection pooling, session management, and transaction controls.
  3. **Visual Verification**: Neo4j's Community Edition includes the Neo4j Browser interface, which can be run locally via Docker. This enables developers and judges to run Cypher queries and visually inspect the graph database state during debugging.
  4. **Production Path**: Using Neo4j at MVP ensures a direct migration path to Neo4j Enterprise (e.g., AuraDB) for post-hackathon enterprise production deployments requiring advanced clustering, security compliance, and role-based access control.

* **Trade-offs & Alternatives**:
  * *FalkorDB*: FalkorDB (Redis-native graph) was considered for its low latency and minimal footprint. However, Neo4j has a much larger ecosystem, more mature documentation, better client SDK support, and a built-in visual browser interface that is critical for real-time hackathon demo validation.
  * *PostgreSQL (Relational Network)*: Implementing adjacency lists or recursive Common Table Expressions (CTEs) in SQL was evaluated. While it avoids running another database container, relational databases do not scale well for deep or arbitrary-depth traversals and quickly become unmaintainable to query.
