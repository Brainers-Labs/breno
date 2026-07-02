# Document State Machine — Company Brain

This document visually describes all lifecycle states of a document as it moves through the ingestion engine.

## State Diagram

```mermaid
stateDiagram-v2
    [*] --> UPLOADING : Client sends multipart request

    UPLOADING --> VALIDATING : Stream received
    UPLOADING --> FAILED : Connection dropped / timeout

    VALIDATING --> VALIDATED : Passes all validators
    VALIDATING --> FAILED : Invalid MIME / Extension / Size / Filename

    VALIDATED --> STORING : SHA-256 hash computed — no duplicate found
    VALIDATED --> QUEUED : Duplicate hash found — returns existing record

    STORING --> STORED : File written to LocalStorage successfully
    STORING --> FAILED : I/O failure during file write

    STORED --> EXTRACTING : Extractor resolved from Registry
    STORED --> FAILED : No matching extractor

    EXTRACTING --> TEXT_EXTRACTED : RawText + word/char/page counts computed
    EXTRACTING --> FAILED : Parser crash / corrupted file

    TEXT_EXTRACTED --> QUEUED : Document + Evidence + ProcessingJob persisted
    TEXT_EXTRACTED --> FAILED : Database write failure

    QUEUED --> PROCESSING : AI worker picks up job (Phase 2.7+)
    PROCESSING --> COMPLETED : Graph nodes + embeddings created
    PROCESSING --> FAILED : AI pipeline failure
    FAILED --> QUEUED : Manual retry triggered

    COMPLETED --> [*]
```

## State Descriptions

| State | Description |
|---|---|
| `UPLOADING` | Client multipart stream is in transit to the API gateway |
| `VALIDATED` | All validators passed: filename, extension, size, MIME, magic bytes |
| `STORED` | File written to storage at `YYYY/MM/DD/UUID.ext` |
| `TEXT_EXTRACTED` | Raw text and metadata extracted from file stream |
| `QUEUED` | Document, Evidence, and ProcessingJob records persisted in PostgreSQL |
| `PROCESSING` | AI worker is extracting entities and building graph nodes (Phase 2.7+) |
| `COMPLETED` | Knowledge graph nodes and embeddings created successfully |
| `FAILED` | Any stage error — document is retained with error trace |

## AI Processing Boundary

> The ingestion engine **STOPS at QUEUED**.
> AI extraction, knowledge graph construction, and semantic embedding begin in **Phase 2.7**.
> The `ProcessingJob` record acts as the handoff token between the two systems.

## Failure Scenarios

| Failure | Trigger | Recovery |
|---|---|---|
| Validation failure | Invalid MIME / ext / size / traversal | Return 400; client must fix and re-upload |
| Storage failure | Disk full / permission error | Retry up to 3 times; mark FAILED |
| Extraction failure | Corrupted ZIP (DOCX) / invalid PDF | Mark FAILED; retain raw file |
| Database failure | Postgres connection timeout | pgxpool retries; rollback on failure |
| AI pipeline failure | LLM timeout / graph write error | Retry job queue; increment retry count |
