# Breno AI Competitive Architecture

## 1. Benchmark roles

Use the competitors as architecture benchmarks, not as templates to copy.

| System | Benchmark role | What Breno should learn |
|---|---|---|
| Hermes | Agent runtime | tools, skills, memory, voice, MCP, messaging, approvals |
| OpenClaw | Agent infrastructure pattern | extensible agent runtime and tool ecosystem |
| Cyndra | Enterprise execution | agents, integrations, workflows, approvals, team, audit, deployment |
| Breno | Context intelligence | persistent context, organizational memory, provenance, governance and continuity |

## 2. Hermes relationship

Hermes currently documents persistent curated memory, MCP integration, voice and a broad set of agent capabilities. Its memory model includes bounded MEMORY.md and USER.md state, while MCP provides external tool access.

Breno should not simply fork the user experience around that model.

Instead, Breno should own:

- canonical context
- organizational memory
- permissions
- provenance
- context compilation
- action governance
- cross-agent portability

Hermes can be used as a reference implementation and, where licensing and engineering review permit, as a runtime component or integration target.

## 3. Cyndra relationship

Cyndra demonstrates the enterprise control plane:

- agents
- integrations
- workflows
- routines
- skills
- knowledge
- team
- audit
- usage
- billing
- deployment

Breno should reach functional parity on the enterprise execution basics over time, while making context continuity the core product identity.

## 4. Do not build a wrapper

A weak architecture is:

`Cyndra UI + OpenClaw + memory`

A stronger architecture is:

`Agent Runtime`
+
`Breno Context Engine`
+
`Breno Organizational Memory`
+
`Breno Governance`
+
`Breno Voice`
+
`Breno Knowledge Model`

## 5. Feature strategy

### Build early

- workspace and identity
- memory
- context engine
- agents
- tools
- approvals
- audit
- core integrations
- voice
- web and mobile surfaces

### Build next

- skills
- routines
- workflows
- artifacts
- channels
- business outcome analytics

### Build as moat

- Teach Breno
- organizational memory graph
- temporal decision history
- process memory
- memory provenance
- memory permissions
- conflict detection
- knowledge decay detection
- context portability

## 6. Competitive moat

The moat should not be:

- 1,000 integrations
- agents
- generic workflows
- one model
- one UI

The strategic moat is accumulated, permission-aware context continuity.

That means:

`Knowledge + Relationships + Decisions + Processes + History + Provenance + Permissions + Portability`

## 7. Architectural test

For every major feature ask:

> Does this make Breno understand the person or organization better, or does it merely add another automation feature?

Both are useful, but the first category deserves disproportionate investment.
