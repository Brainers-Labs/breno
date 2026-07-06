# Retrieval Pipeline Specification

## Company Brain — Phase 2.9

---

## 1. Retrieval Isolation
To guarantee modularity, the `RetrievalService` delegates lookups to four independent, single-responsibility pipelines:
- **`KeywordRetriever`**: Scans PostgreSQL evidence texts using word pattern filters.
- **`SemanticRetriever`**: Calls the similarity provider using query vectors.
- **`GraphRetriever`**: Scans Neo4j relationships.
- **`MetadataRetriever`**: Applies structured document property filters.

---

## 2. Merging & Normalization
The `HybridRetriever` acts as the orchestrator:
1. Runs the independent retrievers sequentially or concurrently.
2. Deduplicates candidates on `ChunkID`.
3. Combines multi-method retrieval flags (e.g. labeling candidates matching both vector and keyword lookups as `HYBRID` mode).
4. Restricts initial search queries to **Top 10** matches per pipeline to limit database processing overhead.
