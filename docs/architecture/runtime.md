# System Runtime Architecture

This document maps the runtime architecture of the Company Brain MVP, specifying how layers interact over REST/HTTP endpoints.

---

## 1. System Runtime Sequence Map (C4 Level 2)

```mermaid
graph TD
    %% Presentation Layer
    Client[Next.js Client UI\nhttp://localhost:3000] <-->|HTTP REST / camelCase JSON| API[Go Backend Gateway\nhttp://localhost:8080]

    %% Monolith Service Modules
    subgraph Go Monolithic Backend (cb-backend)
        API --> Upload[Upload Service]
        API --> Search[Search Service]
        API --> Brain[Brain Service]

        Upload --> Staging[Postgres Staging]
        Search --> Traversal[Cypher Traversal]
        Brain --> RAG[GraphRAG Context Assembler]
        
        RAG --> GLM[GLM API Gateway]
    end

    %% Infrastructure Storage Layer
    Staging <-->|SQL| Postgres[(PostgreSQL\nRelational Metadata)]
    Traversal <-->|Cypher| Neo4j[(Neo4j Community\nProperty Graph)]
    RAG <-->|SQL| Postgres
    RAG <-->|Key-Value| Redis[(Redis Cache\n& Locks)]
    Upload --> Filesystem[(Local Filesystem)]
```

---

## 2. Communication Protocols
*   **Client to Backend**: Clean REST APIs utilizing JSON payloads. All endpoint paths and parameters use camelCase.
*   **Backend to Databases**:
    *   PostgreSQL is queried via standard SQL connections.
    *   Neo4j is queried using Cypher statements over Bolt connections (port 7687).
    *   Redis is queried over TCP key-value command channels (port 6379).
*   **Backend to AI Interactivity**: OpenAI SDK wrapper interface targeting GLM endpoints over HTTPS.
