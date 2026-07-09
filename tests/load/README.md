# Load & Chaos Testing (H5.6)

Performance and resilience are verified two ways: a k6 load test that enforces
SLO thresholds as pass/fail gates, and chaos scripts that assert the service
self-heals under pod loss and DB disruption.

## Load test

`k6_test.js` logs in for a real token, then drives an authenticated read path.
Thresholds mirror the Prometheus recording rules (H5.1) — a breach exits
non-zero, so the run is CI-gateable.

```bash
k6 run \
  -e BASE_URL=https://staging.example.com/api/v1 \
  -e EMAIL=loadtest@example.com \
  -e PASSWORD=... \
  tests/load/k6_test.js
```

Thresholds enforced:

| Metric | Gate |
|--------|------|
| `http_req_duration` p95 | < 1500 ms |
| `http_req_failed` rate | < 5% |
| `checks` pass rate | > 95% |

CI validates the script compiles and archives cleanly on every push
(`k6 archive`, see `.github/workflows/ci.yml`), so it cannot silently rot. The
full load run is executed against staging, not in unit CI, because it needs a
live deployment and seeded credentials.

## Baselines

Record each run here so regressions are visible. Capture the k6 summary
(`--summary-export`) alongside the deployed git SHA and the environment.

| Date | Git SHA | Env | VUs | Reqs | p95 (ms) | Error rate | Result |
|------|---------|-----|-----|------|----------|------------|--------|
| 2026-07-09 | 38da756 | local dev¹ | 25 | 2264 | **7.58** | 97%² | latency ✅ · limiter-bound |
| _pending first staging run_ | — | staging | 25 | — | — | — | — |

¹ **Local dev** = docker-compose, backend under `go run` (interpreted, not a
compiled binary), single node, Postgres/Redis/Neo4j co-located on one laptop.
Treat as a functional smoke + latency floor, **not** a capacity number — a
real staging deploy on provisioned infra is still the baseline of record.

² The 97% is **not failures** — it is the per-endpoint rate limiter (20
req/min/user/endpoint, DEC-004) engaging because this run used a single shared
identity across all 25 VUs, so the shared budget was exhausted in the first
second. The requests that were served returned 200 in **p95 7.58ms / p90
6.40ms / avg 3.44ms / max 70ms** — the API is fast under concurrency; the run
measured the limiter, not throughput. See "Interpreting a run" below.

### Interpreting a run

The API enforces layered per-identity rate limits (`middleware/rate_limit.go`,
DEC-004). A load test must account for them or it measures the limiter:

| Scope | Budget |
|-------|--------|
| auth endpoints (`/auth/login`, `/auth/register`) | 10 / min / IP |
| per endpoint, per user | 20 / min |
| per user (all endpoints) | 60 / min |
| per org (all endpoints) | 300 / min |

Because of the per-endpoint budget, sustained single-endpoint load from **one**
identity caps at 20 req/min regardless of VU count. The default script mode
therefore registers a **distinct tenant per VU** and paces at ~1 req / 3s to
stay within budget, so it measures latency under genuine multi-tenant
concurrency. `-e SHARED=1` reuses one account at 1 req/s to deliberately
exercise the limiter (what the row above captured).

> Self-registration of N tenants needs the target to permit it — the local
> instance's 10/min auth limiter caps rapid provisioning at ~10 users. On
> staging, either raise limits for the load-test window or pre-seed the tenants;
> otherwise use `SHARED=1`.

## Chaos

Both scripts assert recovery and exit non-zero on failure. Run against staging.

```bash
# Kill a random API pod; assert health holds and replicas recover.
NAMESPACE=brainers-prod DEPLOY=brainers-api \
  HEALTH_URL=https://staging.example.com/healthz \
  tests/chaos/pod-kill.sh

# Sever DB connections; assert the API reconnects without a manual restart.
MODE=kill-conn ADMIN_DSN=postgres://... \
  HEALTH_URL=https://staging.example.com/readyz \
  tests/chaos/db-failover.sh
```

What each proves:

- **pod-kill** — with >=2 replicas plus bounded worker pools (H2.2), losing one
  pod does not drop availability; the deployment returns to full readiness.
- **db-failover** — pgxpool reconnects and in-flight work is retried via the
  transactional outbox (H2.1) and workflow crash recovery (H2.3) rather than
  lost; the API restores readiness on its own.

### Chaos results

| Date | Git SHA | Env | Scenario | Result |
|------|---------|-----|----------|--------|
| 2026-07-09 | 38da756 | local dev | db-failover (kill-conn) | ✅ readiness restored **~1s** after all DB backends terminated, no manual restart |
| _pending_ | — | staging | pod-kill | needs a k8s cluster³ |

³ `pod-kill.sh` drives `kubectl` against a Deployment with ≥2 replicas, so it
requires a real Kubernetes target — it cannot run on the local docker-compose
stack (single container, no orchestrator). Run it against staging.
