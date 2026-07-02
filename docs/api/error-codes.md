# Company Brain API — Standard Error Codes Catalog

This document registers all standardized runtime error codes exposed by the Company Brain Monolith API gateway.

---

| Error Code | HTTP Status | Meaning | Suggested Client Action |
|---|---|---|---|
| `INVALID_PAYLOAD_FORMAT` | `400 Bad Request` | The provided request JSON body is syntactically invalid, malformed, or fails strict verification schema constraints. | Inspect parameters casing, type matches, and ensure valid JSON layout syntax. |
| `UNAUTHORIZED_ACCESS` | `401 Unauthorized` | The request is missing credentials or includes invalid authentication credentials. | Validate that a correct `X-Hackathon-Token` or auth header is present. |
| `RESOURCE_NOT_FOUND` | `404 Not Found` | The requested route path does not exist, or the targeted database record ID is missing. | Verify URL string values and identifier tokens. |
| `REQUEST_TIMEOUT` | `504 Gateway Timeout` | The processing request exceeded the maximum runtime boundary (30 seconds) and was terminated. | Retry the request later, or split raw document payloads into smaller parts. |
| `PANIC_RECOVERY_ERROR` | `500 Internal Error` | An unexpected panic crash was intercepted on the server during runtime. | Contact the backend engineering squad for code logs diagnostics. |
| `INTERNAL_SERVER_ERROR` | `500 Internal Error` | An unexpected database connectivity loss or filesystem read failure occurred. | Check API health metrics before repeating operations. |
| `RATE_LIMIT_EXCEEDED` | `429 Too Many Requests` | The client exceeded the allowed number of requests per minute (e.g. LLM API limit protection). | Implement exponential backoff sleep routines before retrying. |
