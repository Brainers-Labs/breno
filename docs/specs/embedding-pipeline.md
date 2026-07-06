# Embedding Pipeline Specification

## Company Brain — Phase 2.9

---

## 1. Pipeline Stages
After document ingestion is successfully processed:

```
Chunks (Evidence)
   │
   ▼
1. Extract text boundaries & metadata
   │
   ▼
2. Call EmbeddingProvider (ZhipuAI / Mock)
   │
   ▼
3. Map version parameters & dimensions
   │
   ▼
4. Upsert into PostgreSQL DB (evidence_embeddings table)
```

---

## 2. Embedding Model Versioning
To support future indices migrations, every embedding row contains explicit metadata properties:
- `model_name`: The active model identifier (e.g., `embedding-2`).
- `model_version`: Active model api parameters version (e.g., `v1.0`).
- `dimensions`: Total vector values count (e.g., `1024` for GLM, `1536` for Mock).
- `processing_run_id`: Ingestion pipeline run primary identifier mapping.
- `document_version`: Sequence number of the parent source document version.
