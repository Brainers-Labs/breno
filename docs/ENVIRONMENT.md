# Environment Reference

The canonical template is [`.env.example`](../.env.example). Copy it to `.env`
for local development and fill only what you need. **Never commit `.env`.**

This page documents the variables that are read by the Go API but are easy to
miss from the template, plus the groups a new environment needs.

## Required for a working local API

| Variable | Purpose |
|---|---|
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` | Postgres connection |
| `REDIS_HOST`, `REDIS_PORT` | Redis (cache, rate limits, sessions) |
| `NEO4J_URI`, `NEO4J_USER`, `NEO4J_PASSWORD` | Knowledge graph |
| `JWT_SECRET` | Session signing; generate a random 32-byte value |
| `CREDENTIAL_ENCRYPTION_KEY` | AES-256-GCM key for stored connector credentials |
| `S3_*` / `MINIO_*` | Object storage (MinIO locally, S3/R2 in cloud) |

`MIGRATE_ON_START=true` applies the SQL migrations at startup in local/dev.
Production runs `cmd/migrate` as a pre-deploy step instead.

## Optional providers

| Variable | Purpose |
|---|---|
| `GEMINI_API_KEY` | Default model, embeddings, vision/audio |
| `OPENAI_API_KEY` | Optional transcription/embeddings |
| `ANTHROPIC_API_KEY` | Optional second-opinion model |
| `QWEN_API_KEY`, `QWEN_API_BASE`, `QWEN_MODEL_NAME` | Qwen route |
| `GLM_API_KEY` | GLM route |
| `OPENAI_API_BASE` | OpenAI-compatible base URL |
| `OPENAI_MODEL` | Override the OpenAI model id |

## Connector credentials

| Variable | Purpose |
|---|---|
| `CONNECTOR_MICROSOFT_CLIENT_ID` / `_SECRET` / `_TENANT_ID` | Teams, OneDrive, Outlook, SharePoint |
| `CONNECTOR_SALESFORCE_CLIENT_ID` / `_SECRET` / `_LOGIN_URL` | Salesforce |
| `NANGO_SERVER_URL`, `NANGO_SECRET_KEY` | Nango-backed integrations |

## Observability

| Variable | Purpose |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP collector (Tempo locally) |
| `OTEL_EXPORTER_OTLP_HEADERS` | Collector auth headers |
| `SENTRY_DSN`, `NEXT_PUBLIC_SENTRY_DSN` | Error tracking (server / browser) |
| `GRAFANA_*` | Grafana provisioning, if used |

## Coding employee (C0)

| Variable | Purpose |
|---|---|
| `OPENCODE_URL` | OpenCode API root, e.g. `http://host.docker.internal:4097/api`; empty disables launches |
| `OPENCODE_USERNAME` | Basic-auth user (default `opencode`) |
| `OPENCODE_PASSWORD` | Basic-auth password; match `OPENCODE_SERVER_PASSWORD` |
| `GOOGLE_GENERATIVE_AI_API_KEY` | Read by the OpenCode server, not the Go API |

## Test, evaluation and local-only variables

These are documented at the end of `.env.example`. They are optional for a
running API; set them only when the matching test or feature is in use.

| Variable | Used for |
|---|---|
| `EMAIL_PREVIEW_DIR` | Local email preview output |
| `EMAIL_SEND_TO` | Local email test recipient |
| `EVAL_EMBEDDING`, `EVAL_FUSION`, `EVAL_GATE` | Retrieval evaluation toggles |
| `GEMINI_REASONING_EFFORT` | Gemini reasoning effort |
| `GITHUB_TOKEN` | GitHub connector/tests |
| `LIVE_NET` | Enables live network tests |
| `NANGO_LIVE_CONNECTION`, `_INTEGRATION`, `_KEY`, `_PROVIDER`, `_URL` | Nango live-test helpers |
| `SEARCH_FUSION` | Retrieval fusion toggle |
| `TAVILY_API_BASE` | Tavily search base URL |
| `TEST_NEO4J_URI`, `TEST_NEO4J_USER`, `TEST_NEO4J_PASSWORD` | Neo4j integration tests |
| `TEST_PG_DSN` | Postgres integration tests; without it they skip |
| `TEST_REDIS_ADDR` | Redis integration tests |

## Test environment

Integration tests need real services:

```bash
docker compose up -d postgres neo4j redis minio
export TEST_PG_DSN='postgres://postgres:postgres@localhost:5432/company_brain_dev?sslmode=disable'
export TEST_REDIS_ADDR='localhost:6379'
cd apps/api && go test ./...
```

When `CI=true`, missing `TEST_PG_DSN` should fail rather than skip; see
`docs/ENGINEERING_PRINCIPLES.md`.
