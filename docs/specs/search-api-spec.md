# Search API Specification

## Company Brain — Phase 2.9

---

## 1. REST Endpoints Summary

### POST `/api/v1/search/ask`
Triggers full RAG completion loop.
- **Request**:
  ```json
  {
    "question": "Who owns payroll in TechCorp?",
    "mode": "HYBRID"
  }
  ```
- **Response**:
  ```json
  {
    "success": true,
    "data": {
      "answer": "Jane Smith owns payroll...",
      "confidence": 0.89,
      "search_mode": "HYBRID",
      "prompt_version": "v1.0",
      "model_version": "glm-4-flash",
      "retrieval_version": "v1.0",
      "processing_time_ms": 320,
      "evidence": [
        {
          "chunk_id": "chunk-uuid",
          "document_id": "doc-uuid",
          "text": "Jane Smith is responsible for payroll.",
          "final_score": 0.92
        }
      ],
      "history_id": "run-uuid",
      "suggestions": [
        "Who owns TechCorp?",
        "Which policies mention TechCorp?"
      ]
    }
  }
  ```

---

### POST `/api/v1/search/query`
Returns ONLY the retrieved candidates context for debugging purposes (no LLM generation).
- **Request**:
  ```json
  {
    "query": "Jane Smith",
    "mode": "HYBRID"
  }
  ```
- **Response**:
  ```json
  {
    "success": true,
    "data": [
      {
        "chunk_id": "uuid",
        "text": "Jane Smith...",
        "semantic_score": 0.92,
        "keyword_score": 0.80,
        "graph_score": 0.95,
        "final_score": 0.91
      }
    ]
  }
  ```

---

### POST `/api/v1/search/feedback`
Applies quality feedback metadata tags.
- **Request**:
  ```json
  {
    "history_id": "history-uuid",
    "rating": "thumb_up"
  }
  ```

---

### GET `/api/v1/search/history`
Lists standard logs.
- **Query Parameter**: `limit=20` (default)
- **Response**:
  ```json
  {
    "success": true,
    "data": [
      {
        "id": "history-uuid",
        "question": "What is our data retention policy?",
        "answer": "Data retention...",
        "confidence": 0.95
      }
    ]
  }
  ```
