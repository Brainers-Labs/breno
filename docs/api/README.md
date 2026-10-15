# Breno public API

Your knowledge stays with you. The public API lets your own scripts and tools
take knowledge out of Breno and put it back in, with the same access rules as
the app. The full contract is `docs/openapi.yaml` (served at `/api/v1/openapi.json`);
the operations tagged `public-api` are the ones described here.

## 1. Get a token

1. In Breno, open **Settings → Connect AI**.
2. Create a token, give it a name and choose its scopes and expiry.
3. Copy it. It starts with `sirmx_mcp_` and is shown only once.

The same token works on the MCP endpoint and on the REST API below. Send it as:

```
Authorization: Bearer sirmx_mcp_…
```

A token belongs to you in one workspace. It sees exactly what you can see:
spaces you belong to, sensitivity labels you are cleared for, and your own
private items. It stops working at once when you revoke it, it expires, you
leave the workspace, your account is erased, or the workspace is deleted.

Tokens issued to an OAuth connector (Claude.ai, ChatGPT) work only on the MCP
endpoint; the REST API answers `401 TOKEN_AUDIENCE_MISMATCH`.

## 2. Scopes

| Scope | Operation | Route |
|---|---|---|
| `read` | List documents (filters, paging) | `GET /api/v1/documents` |
| `read` | List documents as cards (with summaries) | `GET /api/v1/documents/cards` |
| `read` | Get a document | `GET /api/v1/documents/{id}` |
| `read` | Full extracted text | `GET /api/v1/documents/{id}/text` |
| `read` | Note content | `GET /api/v1/documents/{id}/content` |
| `read` | Search passages (no generation) | `POST /api/v1/search/query` |
| `read` | List native connectors | `GET /api/v1/connectors` |
| `read` | List connected sources with sync status | `GET /api/v1/integrations/connections` |
| `ask` | Grounded answer with citations | `POST /api/v1/search/ask` |
| `ask` | Streamed answer (server-sent events) | `GET /api/v1/search/ask/stream` |
| `export` | JSON bundle | `POST /api/v1/knowledge/export` |
| `export` | ZIP of Markdown files | `POST /api/v1/knowledge/export/zip` |
| `export` | Start an asynchronous export | `POST /api/v1/knowledge/exports` |
| `export` | Download a finished export archive | `GET /api/v1/knowledge/exports/{id}/download` |
| `write` | Upload a file | `POST /api/v1/documents/upload` |
| `write` | Capture a link | `POST /api/v1/documents/capture` |
| `write` | Edit one of your own notes | `PATCH /api/v1/documents/{id}/content` |

Every other endpoint (deleting, sharing, members, settings, token management,
connecting sources, …) refuses tokens with `403 SESSION_REQUIRED`, so a leaked
token can never administer your workspace. Viewers can't write with a token
either. Uploads, captures, note edits and exports made with a token are
recorded in the workspace audit log with the token's id.

`GET /documents` filters: `source_type`, `status`, `space_id`, `tag`,
`owner` (a user id or `me`), `q` (title contains), `updated_since` (RFC 3339),
plus `limit` (max 200) and `offset`.

## 3. Examples

### curl

```bash
export BRENO=https://breno.example.com/api/v1
export TOKEN=sirmx_mcp_…

# List your notes changed this week
curl -s -H "Authorization: Bearer $TOKEN" \
  "$BRENO/documents?source_type=note&updated_since=2026-10-01T00:00:00Z&limit=50"

# Search without generating an answer
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"query":"data retention policy"}' "$BRENO/search/query"

# Ask (scope ask)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"question":"What did we decide about the Q3 launch?"}' "$BRENO/search/ask"

# Export everything you can read as Markdown (scope export)
curl -s -X POST -H "Authorization: Bearer $TOKEN" -o breno-export.zip "$BRENO/knowledge/export/zip"

# Add knowledge (scope write)
curl -s -H "Authorization: Bearer $TOKEN" -F file=@report.pdf "$BRENO/documents/upload"
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/article"}' "$BRENO/documents/capture"
```

### TypeScript (`packages/sdk-ts`)

```ts
import { BrenoClient, RateLimitError } from '@brainers/sdk-ts';

const breno = new BrenoClient({ baseUrl: 'https://breno.example.com', token: process.env.BRENO_TOKEN! });

for await (const doc of breno.iterateDocuments({ owner: 'me' })) console.log(doc.title);
const answer = await breno.ask('What is our refund policy?');
answer.evidence.forEach((c) => console.log(c.source?.url ?? c.document_id));
await breno.captureNote('Standup 8 Oct', '- shipped the REST API');
```

### Go (`packages/sdk-go`)

```go
c := client.NewClient(client.Config{BaseURL: "https://breno.example.com", Token: os.Getenv("BRENO_TOKEN")})
it := c.Documents(client.ListOptions{SourceType: "note"})
for it.Next(ctx) {
	fmt.Println(it.Document().Title)
}
bundle, err := c.Export(ctx)
```

## 4. Rate limits

- 120 requests per minute per token, 300 per minute per IP address for token traffic.
- The workspace's normal per-user limits also apply.
- Over the limit you get `429 RATE_LIMIT_EXCEEDED` with a `Retry-After` header (seconds).

## 5. Errors

Every error uses one envelope:

```json
{ "success": false, "error": { "code": "INSUFFICIENT_SCOPE", "message": "This token lacks the 'export' scope", "details": { "required_scope": "export" } } }
```

| Status | Code | Meaning |
|---|---|---|
| 400 | `INVALID_FILTER`, `INVALID_BODY`, … | Bad request |
| 401 | `INVALID_TOKEN` | Unknown, expired or revoked token, or you lost access to the workspace |
| 401 | `TOKEN_AUDIENCE_MISMATCH` | An OAuth connector token used on the REST API |
| 403 | `INSUFFICIENT_SCOPE` | The token lacks the scope (`details.required_scope`) |
| 403 | `SESSION_REQUIRED` | The endpoint isn't part of the public API |
| 403 | `TOKEN_OWN_NOTES_ONLY` | A token can edit only notes its owner created |
| 403 | `READ_ONLY_ROLE` | Viewers can't make changes |
| 404 | `NOT_FOUND` | No such item, or one you can't read |
| 422 | `SOURCE_UNSUPPORTED` | A link Breno can't read; nothing was saved |
| 429 | `RATE_LIMIT_EXCEEDED` | Slow down; retry after `Retry-After` |

## 6. Keeping the contract honest

- `internal/apidocs/public_api_test.go` fails if the token allowlist, the router
  and the spec's `public-api` operations disagree (either direction, including
  scopes), or if a public schema's fields differ from what the server writes.
- Both SDKs test their models against the spec's schemas.
