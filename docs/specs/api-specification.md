# API Specification — Documents Service

Details of HTTP routes, request schemas, response codes, validation parameters, and mock payloads.

## 1. Endpoints Mappings

### POST `/api/v1/documents/upload`
*   **Description**: Ingests a new document.
*   **Format**: `multipart/form-data`
*   **Parameters**:
    *   `file`: Binary payload (.txt, .md, .pdf, .docx). Max size: 10MB.
    *   `org_id`: Tenant UUID string parameter.
*   **Response Codes**:
    *   `201 Created`: Ingestion succeeded (or duplicate detected).
    *   `400 Bad Request`: Validation failure (corrupted files, unsupported types).
    *   `413 Payload Too Large`: Size limit exceeded.
    *   `500 Internal Error`: Storage or DB failures.

*   **Example Response (`201 Created`)**:
    ```json
    {
      "success": true,
      "data": {
        "id": "00000000-0000-0000-0000-000000000004",
        "status": "queued",
        "job_id": "8f4a6217-3e89-df9c-8b74-2a7e28bdf02d",
        "metadata": {
          "filename": "adr-008.md",
          "mime_type": "text/markdown",
          "size": 1425,
          "content_hash": "8f4a62173e89df9c8b742a7e28bdf02d919aefcb10c4d8721e7845fef1092a4e",
          "word_count": 210,
          "character_count": 1425
        }
      }
    }
    ```

---

### GET `/api/v1/documents`
*   **Description**: Lists active documents for an organization.
*   **Query Parameters**:
    *   `org_id`: Target organization UUID.
*   **Response (`200 OK`)**:
    ```json
    {
      "success": true,
      "data": [
        {
          "id": "00000000-0000-0000-0000-000000000004",
          "org_id": "00000000-0000-0000-0000-000000000001",
          "title": "ADR-008: Local Development Infrastructure",
          "status": "completed",
          "created_at": "2026-07-02T16:04:30Z"
        }
      ]
    }
    ```

---

### GET `/api/v1/documents/{id}`
*   **Description**: Retrieves details for a specific document.
*   **Response (`200 OK`)**:
    ```json
    {
      "success": true,
      "data": {
        "id": "00000000-0000-0000-0000-000000000004",
        "org_id": "00000000-0000-0000-0000-000000000001",
        "title": "ADR-008: Local Development Infrastructure",
        "content_hash": "8f4a62173e89df9c8b742a7e28bdf02d919aefcb10c4d8721e7845fef1092a4e",
        "status": "completed",
        "created_at": "2026-07-02T16:04:30Z"
      }
    }
    ```

---

### DELETE `/api/v1/documents/{id}`
*   **Description**: Soft deletes a document (updates `deleted_at`).
*   **Response (`200 OK`)**:
    ```json
    {
      "success": true,
      "data": {
        "message": "Document deleted successfully"
      }
    }
    ```
