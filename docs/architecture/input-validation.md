# Input Validation

Validation is part of the authorization boundary: a malformed request must fail
before it reaches a service or a query.

## Layers

| Layer | Rule |
|---|---|
| Edge/proxy | Body size limits, header limits, request timeouts |
| Next.js BFF | Zod schema per route; reject unknown fields; forward only the typed shape |
| Go HTTP handler | Decode with `DisallowUnknownFields` where the contract is strict; validate required/format/length; map to 400 with a stable code |
| Application service | Re-check invariants that callers cannot be trusted to enforce (role, tenant, state) |
| Database | Parameterized SQL only; constraints/FKs/RLS as the last line |

## Go

- Prefer a typed request struct with explicit `json` tags.
- Decode with a size limit: `http.MaxBytesReader`.
- Reject unknown fields for new APIs; keep compatibility only where a client
  already depends on it.
- Validate strings by rune count, not bytes, for user-visible limits.
- Never build SQL with string concatenation; use `$1` placeholders.
- Normalize enums in one place (`docattr.NormalizeVisibility`, scope parsers).
- Return `response.Error(w, status, CODE, message, nil)`; do not leak internals.

Example shape:

```go
type createRequest struct {
    Title string `json:"title"`
    Body  string `json:"body"`
}

dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
dec.DisallowUnknownFields()
if err := dec.Decode(&req); err != nil {
    response.Error(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body", nil)
    return
}
if strings.TrimSpace(req.Title) == "" || utf8.RuneCountInString(req.Body) > maxBody {
    response.Error(w, http.StatusBadRequest, "INVALID_INPUT", "title and body are required", nil)
    return
}
```

## TypeScript BFF

- One Zod schema per route in `apps/web/app/api/**`.
- `schema.safeParse`; on failure return `400` with the same error envelope as Go.
- Do not forward the raw body; forward `parsed.data`.
- Keep server-only secrets out of schemas that can be imported by a client
  component.

## MCP tools

- Every tool declares a JSON schema; the transport validates arguments before
  dispatch.
- Scope checks run before the handler (`read`, `write`, `ask`, `export`).
- Tool results never echo secrets; errors are classified (`isError`, stable
  text).

## Uploads

- MIME and extension allowlist; size capped by `UPLOAD_MAX_BYTES`.
- Extractors are chosen by content, not by filename alone.
- Files are stored outside the web root and served through an authorized
  download route.

## What not to do

- Do not rely on client-side validation.
- Do not trust `org_id`, `user_id`, `role` or `visibility` from the body; derive
  them from the session/token.
- Do not log request bodies containing tokens, passwords or connector secrets.
