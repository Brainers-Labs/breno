# Document Lifecycle Specification

This document details the states, transitions, failure modes, and auditing events of document ingestion.

## 1. Lifecycle State Machine Diagram
```mermaid
stateDiagram-v2
    [*] --> UPLOADED : Receive Stream
    UPLOADED --> VALIDATED : Validate size/mime/ext
    UPLOADED --> FAILED : Validation failure
    VALIDATED --> STORED : Write file to LocalStorage
    VALIDATED --> FAILED : Storage write failure
    STORED --> TEXT_EXTRACTED : Extractor text extraction
    STORED --> FAILED : Extraction failure
    TEXT_EXTRACTED --> QUEUED : Persist metadata & Create processing job
    TEXT_EXTRACTED --> FAILED : Database write failure
    QUEUED --> [*] : Ready for AI processing
```

## 2. Ingestion Stages

### Upload (`UPLOADED`)
*   **Action**: A multipart client upload stream is received at the HTTP gateway.
*   **Audit**: Request ID is matched, original filename is captured, and transfer timer starts.

### Validation (`VALIDATED`)
*   **Action**: File headers are inspected to verify size limits (< 10MB) and confirm supported MIME type/extensions (.txt, .md, .pdf, .docx).
*   **Failure Scenario**: Unsupported formats trigger `INVALID_PAYLOAD_FORMAT` errors, and the pipeline terminates.

### Storage (`STORED`)
*   **Action**: Computes the SHA-256 hash. Queries PostgreSQL to detect duplicates. If a match is found, the upload terminates and returns the existing document ID. Otherwise, the stream is written to storage: `storage/YYYY/MM/DD/{document-id}/{original-filename}`.
*   **Failure Scenario**: Filesystem write timeouts trigger automated rollback deletes.

### Text Extraction (`TEXT_EXTRACTED`)
*   **Action**: The file is scanned using the corresponding extractor to collect word count, character count, page count, and language stubs.
*   **Failure Scenario**: Parsing crashes write errors to logging channels and mark the document as `FAILED`.

### Job Queueing (`QUEUED`)
*   **Action**: PostgreSQL inserts the document record, the parsed evidence snippet, and a `queued` processing job row inside a database transaction.

---

## 3. Failure & Retry Considerations
*   **Validation Failures**: Not retryable. Client is returned HTTP 400 Bad Request.
*   **Storage/Database write failures**: Retryable. The database connection pool retries transactions up to 3 times before failing.
