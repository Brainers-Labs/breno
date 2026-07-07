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

Record each staging run here so regressions are visible. Capture the k6 summary
(`--summary-export`) alongside the deployed git SHA.

| Date | Git SHA | VUs | Reqs | p95 (ms) | Error rate | Result |
|------|---------|-----|------|----------|------------|--------|
| _pending first staging run_ | — | 25 | — | — | — | — |

> These are intentionally blank until run against a real staging deploy —
> fabricated numbers would be worse than none. Fill the row from the k6 summary
> of the first staging run; treat it as the regression baseline thereafter.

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
