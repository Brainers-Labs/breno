# AI Processing Specification

## Company Brain — Phase 2.7

---

## Pipeline Overview

The AI Processing Pipeline transforms QUEUED documents into structured organizational knowledge. It is completely separate from the Document Ingestion Engine (Phase 2.6). The handoff token between the two systems is the `ProcessingJob` record.

```
QUEUED → PROCESSING → COMPLETED
                    → FAILED
```

---

## 14 Pipeline Stages

| # | Stage | Implementation | Failure Mode |
|---|---|---|---|
| 1 | **Load job** | `ProcessingJobRepository.GetByJobID` | Abort — job not found |
| 2 | **Load extracted text** | `EvidenceRepository.ListByDocument` | Abort — no evidence |
| 3 | **Load document metadata** | `DocumentRepository.GetByID` | Abort — doc not found |
| 4 | **Normalize whitespace** | `normalizeText()` in pipeline service | Abort — empty after normalization |
| 5 | **Chunk document** | `RecursiveChunker.Chunk()` | Abort — chunking error |
| 6 | **Build prompt** | `prompts.BuildChunkPrompt()` | Non-failing — per chunk |
| 7 | **Call ModelProvider** | `GLMProvider.Generate()` with retry | Retry up to 3× — skip chunk on failure |
| 8 | **Parse JSON** | `schema.ParseAndValidate()` | Skip chunk — log warning |
| 9 | **Validate schema** | Multi-field validator | Skip chunk — log warning |
| 10 | **Compute confidence** | `confidence.Compute()` | Non-failing — returns zero score |
| 11 | **Build entities/relationships** | TempID → UUID resolution | Log and skip broken relationships |
| 12 | **Persist entities** | `AIEntityRepository.Create()` | Log and continue |
| 13 | **Persist relationships** | `AIRelationshipRepository.Create()` | Log and continue |
| 13b | **Sync to Neo4j** | `KnowledgeGraphRepository.*` | Non-fatal — Postgres is source of truth |
| 14 | **Persist analysis summary** | `AIAnalysisResultRepository.Upsert()` | Log and continue — mark job done |

---

## AI Boundary

> The ingestion engine **stops at QUEUED**. No AI code exists in the ingestion layer.
> The AI pipeline **starts at QUEUED**. No ingestion logic exists in the pipeline.

The `ProcessingJob.ID` is the only coupling between the two systems.

---

## Worker Architecture

- **Mode**: Goroutine embedded in the API server process
- **Poll interval**: 5 seconds
- **Batch limit**: 5 jobs per poll cycle
- **Shutdown**: Context cancellation — worker finishes current job then stops
- **Future scaling**: Replace with Asynq / Temporal / NATS JetStream — no architecture changes needed

---

## Per-Chunk Processing

Each document chunk is processed independently. A failure in one chunk is logged as a warning and the pipeline continues with the remaining chunks. This means:

- Partially corrupted documents still yield usable knowledge
- Chunking failures do not abort the entire job
- The final confidence score reflects all successful chunks
