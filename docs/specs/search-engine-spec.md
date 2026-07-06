# Search Engine Specification

## Company Brain — Phase 2.9

---

## 1. Hybrid Search Architecture
To balance semantic understanding and precise keyword matches, the system combines:
1. **Full-Text Keyword Matching**: Queries the SQL index for exact term matches.
2. **Semantic Vector Search**: Maps concepts using multi-dimensional embedding space.
3. **Graph Neighborhood context**: Traverses Neo4j to find linked entities.
4. **Metadata Constraints**: Filters results by document type, file owner, or age.

---

## 2. Search Mode Classifications
The engine supports explicit search mode toggles exposed by the visual dashboard:
- `HYBRID`: Automatically merges FTS, vector, and graph matches (default).
- `AUTO`: Resolves modes depending on query analyzer intent.
- `EVIDENCE_ONLY`: Returns raw evidence stubs.
- `DOCUMENT_SEARCH`: Searches exclusively over document text.
- `ENTITY_SEARCH`: Searches only over graph entities.
- `RELATIONSHIP_SEARCH`: Searches only over graph relationships.

---

## 3. Retrieval Limits & Guardrails
To optimize latencies and prevent model context bloat:
- Each individual retriever pipeline enforces a strict limit: **Top = 10**.
- The merging loop deduplicates items on `ChunkID`.
- The final context payload is capped at **Top 15** ranked items.
- Caching interfaces (`SearchCache`, `EmbeddingCache`, `PromptCache`) protect the API against redundant request costs.
