# Live end-to-end suite (unmocked)

**Workstream 10D.** The one suite in this repository that drives the real product
against a real database. Everything else — the smoke suite in `apps/web/e2e/`,
the Go integration tests — either mocks the network or substitutes a test
harness. This one does not.

```bash
bash scripts/e2e-live.sh
```

That single command brings the stack up, waits until the API answers
`/api/v1/health/ready`, runs the suite in a real browser against it, tears the
stack down, and exits with the **test result** (0 only when every spec passed).

---

## What it proves

The MVP promise, end to end, with nothing simulated:

| Step | What is exercised | What is asserted |
| --- | --- | --- |
| Sign up | The real `/register` form → the Next.js BFF → `POST /auth/register` on the Go API → a row in Postgres | The API answers 201 with a session; the browser is logged in and navigates off the form |
| Upload | `POST /documents/upload` (multipart) → extractor → chunks → embeddings in pgvector | The item is created and becomes `status: "completed"` — searchable |
| Ask with a citation | `POST /search/ask`, the real RAG path over the real index | A non-empty answer whose `evidence` cites the uploaded document by id |
| Open the cited source | A real Chromium loads `/knowledge/<id>` with the real session cookie | The item's own content renders; the browser is **not** redirected to `/login` |
| Export | `POST /knowledge/exports` → the in-process export worker → MinIO | A finished job, and a downloaded ZIP with real `PK\x03\x04` magic that contains `bundle.json` and the uploaded document, named by its id |
| Delete account | `POST /users` (invite) → `POST /users/{id}/transfer-ownership` → `DELETE /me` | The account is erased: the same credentials no longer sign in |
| MCP (`mcp.spec.ts`) | A hand-rolled MCP Streamable HTTP client against `/mcp`: `initialize` → `tools/list` → `tools/call` × 3 → `DELETE` | `tools/list` advertises `search`/`fetch`/`capture_note`; `search` finds the uploaded item and links at it; `fetch` returns its real content; `capture_note` writes a note that the product's own API then reports as `completed`; `DELETE` answers 204 |

The MCP token is minted through the product's own `POST /mcp/tokens` and is a
real `sirmx_mcp_*` credential, so the tool calls run as that account against the
live database.

## The stack

`docker-compose.e2e.yml` (repo root), project `breno-e2e`:

| Service | Image | Host port |
| --- | --- | --- |
| `postgres` | `pgvector/pgvector:pg17` | 5435 |
| `neo4j` | `neo4j:5.26-community` | 7475 / 7688 |
| `redis` | `redis:7-alpine` | 6385 |
| `minio` | `bitnamilegacy/minio:latest` | 9010 / 9011 |
| `minio-init` | `bitnamilegacy/minio:latest` (creates the bucket, exits) | — |
| `api` | built from `infra/docker/backend/Dockerfile.prod` | 8090 |

Every host port is chosen to collide with nothing the owner already runs
(`ischool-*` on 8080/5434/3002/8091, `breno-pg` on 5433, `breno-redis` on 6380).
The Next.js app is served by Playwright on **3200** from its own dist dir
(`.next-e2e-live`), so it never collides with `next dev` on 3000 or the smoke
suite on 3100.

Two things are worth knowing and are not obvious from the file:

- **Neo4j is not optional.** `bootstrap/container.go` calls
  `neo4j.VerifyConnectivity()` at startup and exits if the graph is unreachable,
  so an API container without Neo4j never serves a request.
- **MinIO comes from Docker Hub, not quay.io.** `quay.io/minio/minio` now answers
  `401 UNAUTHORIZED` for anonymous pulls and resolves to "no such manifest", and
  the image is gone from Docker Hub under `minio/*`; `quay.io/minio/mc` is gone
  too. The Bitnami image is the same MinIO server behind a different publisher —
  same S3 API, same `MINIO_ROOT_USER`/`MINIO_ROOT_PASSWORD`. `docker-compose.yml`
  and the `backup-images` job in `ci.yml` were both moved to it after their
  pinned quay tags stopped resolving; two things that only running it shows are
  recorded in `docker-compose.yml` next to the images (the Bitnami entrypoint
  restarts MinIO once, so a single `mc mb` loses a race, and `mc mb -p
  --ignore-existing` is rejected as two forms of one flag).

## The AI provider — read this before trusting a green run

The **ask-with-a-citation** step needs a model to generate the answer. The
compose file reads `QWEN_API_KEY` (and `GEMINI_API_KEY` / `GLM_API_KEY` /
`OPENAI_API_KEY` / `ANTHROPIC_API_KEY`) from the host environment and passes
them through; there are no credentials committed anywhere in the repository.

Without one of those variables set, that single step is reported **SKIPPED** —
not passed, not faked. Everything else still runs for real, including retrieval:
`retrieval finds the uploaded document and returns it as a citable source`
asserts against `POST /search/query`, which needs no model, and proves the
citation target is real.

Set `E2E_REQUIRE_MODEL=1` to turn that skip into a **failure**, for a run that
must prove the answer path.

```bash
QWEN_API_KEY=… bash scripts/e2e-live.sh        # real answer, real citation
E2E_REQUIRE_MODEL=1 bash scripts/e2e-live.sh   # the skip becomes a failure
```

## Capturing the traces it produces

The suite is the only place the tracing path is exercised against a live API,
so it doubles as the check that OpenTelemetry is wired up. Both halves are off
unless an endpoint is configured (`tracing.Init` in the API and
`instrumentation.node.ts` in the Next server each guard on the variable), so
the default run pays nothing for them.

Two variables, because the two halves see the network differently: the API runs
in a container and reaches the host as `host.docker.internal`; the Next server
is spawned by Playwright **on the host**, where that name does not resolve.

```bash
# a receiver that just dumps the OTLP payloads
cat > /tmp/otlp.js <<'JS'
require('http').createServer((q, s) => { const c = []
  q.on('data', d => c.push(d))
  q.on('end', () => { require('fs').appendFileSync('/tmp/spans.bin', Buffer.concat(c))
    s.writeHead(200).end() }) }).listen(4318, '0.0.0.0')
JS
node /tmp/otlp.js &

OTEL_EXPORTER_OTLP_ENDPOINT=http://host.docker.internal:4318 \
OTEL_SERVICE_NAME=breno-api \
E2E_WEB_OTEL_ENDPOINT=http://127.0.0.1:4318 \
E2E_WEB_OTEL_SERVICE_NAME=breno-web \
E2E_KEEP=1 bash scripts/e2e-live.sh

python3 scripts/otlp-span-tree.py /tmp/spans.bin --list
```

`E2E_WEB_OTEL_ENDPOINT` is set on the Playwright web server only; leaving it
unset blanks the variable for that server rather than letting it inherit the
container-facing value above.

Span names, service names and attribute keys are plain UTF-8 in both encodings,
so `strings` (or a byte regex) is enough to read *what was emitted*:

```bash
strings /tmp/spans.bin | grep -E '^(GET|POST) /|^db\.|^rag\.|^connector\.' | sort -u
```

That is not the same as reading the trace. A payload full of `rag.*` strings
proves those spans exist; it does not prove they belong to the request that
caused them. A `traceparent` that failed to ride along shows up as two unrelated
traces, not as a missing span, so the names look right either way.
`scripts/otlp-span-tree.py` decodes the trace, span and parent-span ids and
prints the tree, which is what settles it.

**The capture holds two encodings, and this is the trap worth knowing about.**
The Go SDK's `otlptracehttp` sends protobuf; the JS
`@opentelemetry/exporter-trace-otlp-http` sends JSON. A protobuf-only walk
parses the start of the file and then stops dead at the first JSON body — so
every span after it, in practice every span from the BFF, silently disappears
and a joined trace reads as two. (It reads as *plausible*, which is worse: the
API's spans are all there and only the correlation is missing.) The tool decodes
both; `--list` is the quick check that it found everything. One run's numbers,
so the shape rather than the exact counts is the point:

```
spans=24424 (json=325, protobuf=24099) traces=23501 spanning-more-than-one-service=14
services: breno-web=325, company-brain-api=24099
```

`spanning-more-than-one-service` above zero is the BFF hop working. Matching a
trace by any span name, not just the root, is how you reach one:

```bash
python3 scripts/otlp-span-tree.py /tmp/spans.bin 'api/v1/spaces' --by-service
```

```
trace 360a38a294d61be52623ff091a384951  root=GET  spans=10  services=breno-web,company-brain-api
  - GET
    - GET /api/spaces
      - executing api route (app) \api\spaces\route
        - GET /api/v1/spaces
          - db.SELECT x3
        - fetch GET http://localhost:8090/api/v1/spaces
      - resolve page components
      - start response
```

One trace, both services: the browser's request, the BFF's server span, the
Next.js route, the Go API's server span and its SQL. The ask pipeline nests
underneath the same way:

```bash
python3 scripts/otlp-span-tree.py /tmp/spans.bin 'search/ask'
```

```
trace b7bf839eb705e324312d2c6be1ed1deb  root=POST /api/v1/search/ask  spans=49
  - POST /api/v1/search/ask
    - db.SELECT x8
    - rag.ask
      - db.INSERT x8
      - db.SELECT x20
      - rag.generate
        - llm.generate
      - rag.context
        - db.SELECT
      - rag.rank
        - db.SELECT
      - rag.retrieve
        - db.SELECT x2
        - db.WITH
      - rag.analyze
```

One root, one trace id, every stage nested under the request that caused it, and
the `db.*` spans under the stage that issued them.

Two things this run cannot show, so an empty result is not a failure: there is
no `connector.sync` span, because Nango is not part of this stack and nothing
schedules a sync, and no `workflow.*` span, because no live flow triggers a
workflow step. Everything else in the ask pipeline is here.

Finally, the log line — the check that the trace an operator is looking at in
Tempo can be found by hand in the logs:

```bash
docker compose -f docker-compose.e2e.yml logs api | grep '"trace_id"' | head -1
```

```json
{"time":"…","level":"INFO","msg":"Request completed","request_id":"…",
 "method":"GET","path":"/api/v1/spaces","status":200,"latency":4172910,
 "ip":"…","trace_id":"360a38a294d61be52623ff091a384951"}
```

That `trace_id` is the same id the tree above is printed under. It reaches the
access log because `middleware.RequestLogger` logs through
`InfoContext(r.Context(), …)`: `logger.NewTraceHandler` reads the span out of
the *record's* context, so a plain `Info` would pass `context.Background()` and
record nothing, however correct the handler is. `accesslog_test.go` pins both
halves — that the line carries the caller's trace id, and that it gains no
`trace_id` key at all when tracing is unconfigured.

## What it deliberately does not cover

- **Not every step goes through the UI.** Sign-up and "open the cited source" are
  driven in a real browser; upload, polling, export and account deletion go
  through the same real API with a real Bearer token. The UI does not expose a
  one-click "poll this job" or "transfer ownership", and putting the whole flow
  behind clicks would test the buttons, not the system.
- **No connector sync.** Nango and the third-party connectors are not part of
  this stack; ingestion is exercised through upload and MCP capture.
- **No email.** Registration does not require a verified address in this
  environment, and no mail is sent or asserted.
- **No billing.** Coins are spent (an ask costs one) but no purchase is made.
- **Not the smoke suite.** It has no route interception by design; see
  `apps/web/playwright.config.ts` for the mocked, fast suite, which stays the
  right tool for UI states.
- **The answer step needs a secret.** CI runs this suite in the `e2e-live` job
  (see `.github/workflows/ci.yml`), which sets `E2E_REQUIRE_MODEL=1` exactly
  when a provider key is present in the repository secrets — so a run with the
  key proves the answer path, and a run without it does not silently claim to.
  A skipped step still means the rest of the flow ran for real.

## Running it by hand

```bash
# everything, with teardown
bash scripts/e2e-live.sh

# leave the stack up afterwards (e.g. to poke at the API)
E2E_KEEP=1 bash scripts/e2e-live.sh

# one spec file, against a stack you already brought up
docker compose -f docker-compose.e2e.yml up -d --build
cd apps/web             # needs @playwright/test (npm install --no-save @playwright/test@1.61.1)
                        # and the chromium browser (npx playwright install chromium)
E2E_API_URL=http://localhost:8090/api/v1 npx playwright test -c playwright.live.config.ts mcp.spec.ts

# tear it down
docker compose -f docker-compose.e2e.yml down -v
```

`docker compose … down -v` removes the volumes too; without it the Postgres,
Neo4j and MinIO data survive and the next run reuses a database it did not
create. The runner always tears down `-v`.

## Files

| Path | What it is |
| --- | --- |
| `docker-compose.e2e.yml` | the stack |
| `apps/web/playwright.live.config.ts` | the live Playwright project (own testDir, own port, no interception) |
| `apps/web/e2e-live/lifecycle.spec.ts` | sign up → upload → ingest → ask → open → export → delete |
| `apps/web/e2e-live/mcp.spec.ts` | a real MCP client against `/mcp` |
| `apps/web/e2e-live/support/api.ts` | envelope-aware HTTP helpers for the live API |
| `apps/web/e2e-live/support/mcp.ts` | the Streamable HTTP MCP client |
| `scripts/e2e-live.sh` | the one-command runner |
| `scripts/otlp-span-tree.py` | rebuilds the span tree from a raw OTLP capture, so a joined trace can be told from two unrelated ones |
