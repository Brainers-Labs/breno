# RAG Sequence Architecture

## Company Brain — Phase 2.9

---

## 1. Retrieval Sequence Flow

```mermaid
sequenceDiagram
    participant UI as Search Dashboard
    participant Handler as SearchHandler
    participant Service as AnswerService
    participant Retriever as HybridRetriever
    participant Ranker as RankingService
    participant LLM as ModelProvider
    participant DB as Postgres DB

    UI->>Handler: POST /api/v1/search/ask
    Handler->>Service: Ask(question, mode)
    Service->>Retriever: Retrieve(sq)
    Retriever->>DB: Scan cosine similarity & FTS
    DB-->>Retriever: Evidence Candidates
    Retriever-->>Service: Unranked Candidates
    Service->>Ranker: Rank(candidates)
    Ranker-->>Service: Top 15 Sorted Candidates
    Service->>LLM: Generate Answer (prompts + context)
    LLM-->>Service: Structured Answer Text
    Service->>DB: SaveHistory(question, answer, stats)
    Service-->>Handler: Answer & Citations JSON
    Handler-->>UI: AskResponse JSON
```
