# Graph Query & API Guide

## Company Brain — Phase 2.8

---

## 1. Cypher Query Design Philosophy
- **Read/Write Segregation**: Queries that update projection facts (`SyncEntities`, `SyncRelationships`) run inside Write transactions. Queries returning canvas views (`GetNodes`, `GetEdges`, `GetSubgraph`) run inside Read transactions.
- **Merge Over Create**: All state insertions use `MERGE` to prevent database fragmentation and ensure idempotency.
- **Indices Scoped by Tenant**: Queries always incorporate `org_id` lookup filters to ensure isolation.

---

## 2. API Endpoint Specification

### GET `/api/v1/graph`
Returns nodes and edges filtered by limits.
- **Response**:
  ```json
  {
    "nodes": [
      {
        "id": "node-uuid",
        "name": "TechCorp",
        "type": "ORGANIZATION",
        "confidence": 0.95
      }
    ],
    "edges": [
      {
        "id": "edge-uuid",
        "type": "USES",
        "source_node_id": "node-uuid-1",
        "target_node_id": "node-uuid-2"
      }
    ]
  }
  ```

### POST `/api/v1/graph/search`
Performs complex string search and category filtering over canonical nodes.
- **Payload**:
  ```json
  {
    "query": "Jane",
    "types": ["PERSON"],
    "limit": 50,
    "offset": 0
  }
  ```

### GET `/api/v1/graph/node/{id}/evidence`
Lists all raw PostgreSQL evidence links supporting a canonical node.
- **Response**:
  ```json
  [
    {
      "id": "postgres-entity-uuid",
      "source_text": "Jane Smith is the main engineer working on Platform Rebuild",
      "confidence": 0.92,
      "extraction_run": "job-uuid"
    }
  ]
  ```

### GET `/api/v1/graph/statistics`
Returns overall graph metrics for widgets.
- **Response**:
  ```json
  {
    "total_entities": 150,
    "total_relationships": 210,
    "graph_density": 0.045
  }
  ```
