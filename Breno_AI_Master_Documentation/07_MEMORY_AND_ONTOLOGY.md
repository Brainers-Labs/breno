# Breno Memory and Ontology

## 1. Canonical entities

### Identity

- User
- Team
- Organization
- Workspace
- Role
- Permission

### Work

- Project
- Task
- Commitment
- Customer
- Incident
- Workflow
- Routine
- Skill
- Process

### Knowledge

- Document
- Conversation
- Message
- Meeting
- Decision
- Policy
- Requirement
- Event
- Preference
- Exception

### Systems

- Integration
- Account
- Tool
- Agent
- Model
- Connector

### Evidence

- Source
- Claim
- Citation
- Verification
- Artifact

## 2. Relationship examples

```text
Person ──MEMBER_OF──> Team
Team ──PART_OF──> Organization
Person ──OWNS──> Project
Project ──HAS_DECISION──> Decision
Decision ──SUPPORTED_BY──> Evidence
Decision ──SUPERSEDES──> Decision
Process ──USES──> Tool
Skill ──IMPLEMENTS──> Process
Workflow ──USES──> Skill
Customer ──HAS_INCIDENT──> Incident
Incident ──RESOLVED_BY──> Decision
```

## 3. Memory object

Minimum fields:

- id
- workspace_id
- type
- content
- source_id
- source_author
- created_at
- observed_at
- updated_at
- confidence
- importance
- sensitivity
- valid_from
- valid_until
- status
- supersedes
- superseded_by
- entity_links
- embedding
- provenance

## 4. Memory states

`CANDIDATE → ACTIVE → VERIFIED → SUPERSEDED → ARCHIVED`

A memory can also be:

`DISPUTED`

when evidence conflicts.

## 5. Memory scopes

- personal
- team
- project
- organization
- restricted domain

Access should be inherited only through explicit policy.

## 6. Memory inheritance

A user may retrieve:

`Personal`
+
`Authorized Team`
+
`Authorized Organization`
+
`Authorized Project`

but inheritance must never bypass restrictions.

## 7. Knowledge graph

The graph should represent relationships and evidence, not duplicate every raw document.

Raw content remains in durable storage.

The graph provides:

- relationships
- identity resolution
- decision lineage
- temporal links
- process links
- source lineage

## 8. Vector search

Embeddings are retrieval aids, not truth.

A high-confidence answer should be supported by source evidence.

## 9. Knowledge decay

Future capability:

- detect stale policies
- detect unused procedures
- identify conflicting versions
- request revalidation
- downgrade confidence over time where appropriate

Decay should be policy-specific. Not all knowledge becomes less true with age.
