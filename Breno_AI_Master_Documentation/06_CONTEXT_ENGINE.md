# Breno Context Engine Specification

## 1. Purpose

The Context Engine is the proprietary core of Breno.

Its job is not to store everything in a prompt.

Its job is to determine:

> What does this person or agent need to know right now, and what are they authorized to know?

## 2. Inputs

- user identity
- organization
- workspace
- team
- task
- conversation
- current application state
- connected systems
- permissions
- policies
- historical context
- memory
- knowledge graph
- workflow state

## 3. Context compilation pipeline

```mermaid
flowchart LR
    Q[User / Agent Request]
    Q --> INTENT[Intent + Task Parsing]
    INTENT --> AUTH[Authorization Filter]
    AUTH --> RETRIEVE[Hybrid Retrieval]
    RETRIEVE --> ENTITY[Entity Resolution]
    ENTITY --> REL[Relationship Expansion]
    REL --> TEMP[Temporal Filtering]
    TEMP --> RANK[Evidence + Relevance Ranking]
    RANK --> POLICY[Policy / Sensitivity Check]
    POLICY --> PACKET[Bounded Context Packet]
    PACKET --> MODEL[Reasoning Model]
```

## 4. Retrieval

Use multiple retrieval strategies:

1. lexical search
2. vector similarity
3. metadata filtering
4. graph traversal
5. temporal filtering
6. source authority
7. recency
8. confidence
9. relationship relevance

Do not rely on embeddings alone.

## 5. Context ranking

A practical ranking score can combine:

`semantic relevance`
+ `entity relevance`
+ `relationship relevance`
+ `recency`
+ `source authority`
+ `confidence`
+ `task relevance`

The exact weights should be learned through evaluation, not assumed permanent.

## 6. Provenance

Every high-value claim should retain:

- source ID
- source type
- source location
- author
- created time
- observed time
- extracted time
- confidence
- verification state
- validity start
- validity end
- superseded-by
- sensitivity

## 7. Temporal intelligence

Breno must distinguish:

- what was true
- when it was true
- when Breno learned it
- whether it is still valid

Example:

`Pricing Policy A`
valid Jan-June

`Pricing Policy B`
valid July-current

The system should not answer a historical question using the current policy.

## 8. Context packet contract

```json
{
  "task": "prepare_customer_response",
  "workspace_id": "ws_123",
  "authorized_entities": [],
  "current_state": [],
  "history": [],
  "decisions": [],
  "policies": [],
  "commitments": [],
  "procedures": [],
  "evidence": [],
  "confidence": 0.92
}
```

This is illustrative, not a final API contract.

## 9. Conflict handling

If sources disagree:

1. preserve both claims
2. identify source authority
3. compare timestamps
4. determine whether one supersedes another
5. mark unresolved conflicts
6. never silently merge contradictory facts

## 10. Memory formation

Not everything becomes durable memory.

Candidate memory should be evaluated using:

- explicit user instruction
- importance
- recurrence
- future usefulness
- source reliability
- sensitivity
- expiry
- workspace scope

## 11. Context portability

The context layer must be independent of:

- one model provider
- one agent runtime
- one UI
- one connector vendor

This is central to Breno's long-term architecture.
