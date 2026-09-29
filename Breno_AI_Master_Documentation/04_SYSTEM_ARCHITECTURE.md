# Breno AI System Architecture

## 1. High-level architecture

```mermaid
flowchart TD
    U[People] --> S[Web / iOS / Future Surfaces]
    S --> API[Breno API]
    API --> AUTH[Identity + Authorization]
    API --> CTX[Context Engine]
    API --> ACT[Action Gateway]

    CTX --> MEM[Memory Service]
    CTX --> KNOW[Knowledge Service]
    CTX --> GRAPH[Relationship / Graph Projection]
    CTX --> RET[Retrieval + Ranking]

    MEM --> PG[(PostgreSQL + pgvector)]
    KNOW --> PG
    GRAPH --> NEO[(Neo4j when justified)]

    ACT --> POLICY[Policy Engine]
    ACT --> TOOLS[Tool Broker]
    TOOLS --> MCP[MCP Gateway]
    TOOLS --> CONN[Connector Layer]
    CONN --> EXT[External Systems]

    API --> WF[Temporal Workflows]
    WF --> ACT
    WF --> CTX

    API --> VOICE[Realtime Voice Gateway]
    VOICE --> LK[LiveKit]
    LK --> AI[Voice / AI Providers]

    ALL[Services] --> OBS[OpenTelemetry]
```

## 2. Architectural principle

The system should separate:

1. identity
2. context
3. reasoning
4. policy
5. execution
6. evidence

The model must never be the final authority for authorization.

## 3. Services

### API service

Go HTTP API for:

- authentication integration
- workspace operations
- memory APIs
- context APIs
- agent APIs
- workflow APIs
- approvals
- audit
- integrations
- streaming

### Context service

Responsible for:

- query understanding
- retrieval planning
- authorization filtering
- entity resolution
- temporal filtering
- relationship expansion
- context packet compilation

### Memory service

Responsible for:

- memory creation
- update
- correction
- archive
- deletion
- confidence
- provenance
- sensitivity
- validity windows

### Tool Broker

Responsible for:

- tool discovery
- tool authorization
- risk classification
- idempotency
- approval requirement
- execution
- audit

### Workflow service

Temporal workers handle long-running, retryable and scheduled work.

### Voice service

LiveKit handles realtime media transport and agent sessions. AI model selection remains provider-neutral.

## 4. Data flow

```mermaid
sequenceDiagram
    participant User
    participant API
    participant Context
    participant Policy
    participant Agent
    participant Tool
    participant Audit

    User->>API: Request
    API->>Context: Build authorized context
    Context->>Policy: Check memory/tool scope
    Policy-->>Context: Allowed context
    Context-->>Agent: Context packet
    Agent->>Tool: Proposed action
    Tool->>Policy: Authorization + risk check
    Policy-->>Tool: Allow / deny / approval
    Tool-->>User: Approval request if needed
    User-->>Tool: Approval
    Tool->>Tool: Execute
    Tool->>Audit: Record action
    Tool-->>User: Result + evidence
```

## 5. Source of truth

PostgreSQL is the primary source of truth.

Use it for:

- identities
- organizations
- memberships
- permissions
- memories
- entities
- events
- evidence
- workflows
- agents
- skills
- approvals
- audit metadata

Use vector search through pgvector.

Use Neo4j as a graph projection when graph traversal workloads justify a separate graph database. Do not make a graph database mandatory for the MVP.

## 6. Event model

Important changes should create immutable domain events:

- MemoryCreated
- MemoryUpdated
- MemoryCorrected
- MemoryArchived
- EntityLinked
- DecisionRecorded
- WorkflowStarted
- WorkflowCompleted
- ToolRequested
- ApprovalRequested
- ApprovalGranted
- ToolExecuted
- ToolFailed
- SourceSynced

Events support auditability, temporal reconstruction and downstream projections.

## 7. Context packet

A context packet should contain:

- task
- user identity
- workspace
- authorized entities
- current state
- relevant history
- decisions
- policies
- active commitments
- relevant procedures
- evidence references
- confidence
- expiration or validity information

The packet should be bounded and task-specific.
