# On-Prem Deployment Option (P8)

BrainOS ships as containers with no SaaS control plane, so on-prem is a
supported deployment shape, not a fork. This guide covers the two shapes and
the sovereignty boundary — what leaves the building and how to stop it.

## Shape 1: single node (docker compose)

Requirements: Docker 24+, 8 GB RAM (16 GB with 10k+ documents), 50 GB disk.

```bash
git clone <your-mirror>/Brainers && cd Brainers
cp .env.example .env        # then fill the REQUIRED matrix below
docker compose up -d        # postgres, redis, neo4j, backend, frontend
./scripts/backup.sh         # verify backups work on day one, not day 300
```

### Required environment matrix

| Variable | Purpose | Notes |
|---|---|---|
| `JWT_SECRET` | session signing | ≥32 chars, rotate = all sessions invalid |
| `CREDENTIAL_ENCRYPTION_KEY` | connector secrets at rest | ≥32 chars; **loss = re-enter every connector credential** |
| `QWEN_API_KEY` / `QWEN_API_BASE` | LLM + embeddings | see sovereignty section |
| `ANTHROPIC_API_KEY` | optional generation fallback | omit for strict single-vendor |
| `POSTGRES_*`, `NEO4J_*`, `REDIS_*` | stores | compose defaults are dev-grade; set real passwords |

## Shape 2: Kubernetes

Manifests in `infra/k8s/` (API + web Deployments, HPA re-enabled post-outbox,
probes, resource limits). Background singletons (AI worker, connector
scheduler, hygiene sweep) are leader-elected, so `replicas > 1` is safe.
Production Dockerfiles: `infra/docker/*/Dockerfile.prod`. Monitoring:
Prometheus rules + Grafana dashboards under `infra/monitoring/` (SLOs and
alerting from H5.1).

## The sovereignty boundary (what leaves the building)

Everything persists locally: documents, evidence, embeddings, graph, memory,
audit. Exactly **one** class of traffic leaves: LLM generation and embedding
calls to `QWEN_API_BASE`.

The provider client is OpenAI-compatible and the base URL is configuration,
not code (`config.go`: `QWEN_API_BASE`). For full air-gap:

```env
QWEN_API_BASE=http://vllm.internal:8000/v1   # vLLM, Ollama, TGI — any
QWEN_API_KEY=anything-nonempty                # OpenAI-compatible endpoint
QWEN_MODEL_NAME=qwen2.5-32b-instruct
```

This portability is proven behavior, not a hope: the platform already runs
against two different bases (DashScope intl; Anthropic fallback via the
routing provider), and switching bases is how the mainland→intl endpoint fix
shipped. Embeddings follow the same base; keep 1024-dim output or re-run the
embedding backfill after changing models. **Model quality is yours to own
on-prem** — re-run the retrieval eval and G3/G4 behavior checks after any
model swap (the harnesses are in-repo).

## Operations inside the wall

- **Backups/DR:** `scripts/backup.sh` / `scripts/restore.sh` (Postgres +
  Neo4j + storage); drill performed in H2.5.
- **Ops psql:** several tables carry FORCE RLS — use `SET row_security = off`
  in maintenance sessions or reads silently return nothing.
- **Pruning:** the daily hygiene sweep runs in-process;
  `POST /api/v1/hygiene/run` (org admin) for on-demand passes.
- **Identity:** OIDC/SSO + SCIM foundation (H1.3) points at your IdP.
- **Compliance:** DSR export/delete endpoints (H5.5) work identically on-prem.

## Sizing guidance (from the load ladder)

See `docs/baselines/load-ladder.md` for measured retrieval latency and quality
at 100 / 1k / 10k documents on a single-node deployment; scale Postgres
memory before anything else — the HNSW index is the working set that matters.
