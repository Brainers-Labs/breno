# Breno Connectors, MCP and Tool Broker

## 1. Principle

Breno should not attempt to hand-build 1,000 integrations.

Build the abstraction and use the ecosystem.

## 2. Connector architecture

```mermaid
flowchart TD
    B[Breno]
    B --> REG[Integration Registry]
    REG --> AUTH[OAuth / Credential Layer]
    REG --> BROKER[Tool Broker]
    BROKER --> NANGO[Nango]
    BROKER --> MCP[MCP Gateway]
    BROKER --> NATIVE[Native Breno Connectors]
    NANGO --> APIS[Third-party APIs]
    MCP --> SERVERS[MCP Servers]
    NATIVE --> SYSTEMS[Strategic Systems]
```

## 3. Nango

Recommended as the broad connector and authorization layer.

Use it for:

- OAuth
- token refresh
- connection management
- broad API coverage
- connector execution

Keep Breno's canonical data model independent of Nango.

## 4. MCP

MCP should be the interoperability boundary for tools and external AI systems.

Use MCP for:

- external tool servers
- internal tools
- remote tools
- agent interoperability
- tool discovery

Do not expose every tool automatically.

Breno should filter tools through the Tool Broker.

## 5. Native connectors

Build native connectors when:

- permission semantics are complex
- sync fidelity matters
- deep event support is required
- strategic customers require special behavior
- connector vendor abstractions become limiting

## 6. Integration Registry

Each integration should define:

- provider
- auth type
- scopes
- capabilities
- read operations
- write operations
- webhook support
- polling support
- rate limits
- risk classification
- data classification
- tenant behavior
- audit mapping

## 7. Credential model

Credentials should never be placed in prompts or normal application logs.

Use:

- encrypted secret storage
- short-lived access tokens where possible
- scoped permissions
- token rotation
- revocation
- per-tenant isolation

## 8. Sync model

Prefer event-driven sync when available.

Otherwise:

`Poll → Normalize → Deduplicate → Extract → Link → Store → Index`

## 9. Idempotency

Every write operation should have an idempotency strategy.

Example:

`external_provider + tenant + operation + external_event_id`

prevents duplicate processing.

## 10. Connector roadmap

### Initial

- Google Workspace
- Slack
- GitHub
- Jira or Linear
- file uploads
- calendar
- email

### Next

- Microsoft 365
- CRM
- support
- finance
- ERP
- internal APIs

### Later

- messaging channels
- vertical-specific systems
- private enterprise connectors

## 11. Open standard strategy

Breno should support MCP without making MCP the internal data model.

MCP is an interoperability protocol.

Breno's context and governance models remain canonical.
