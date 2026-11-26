# Service Levels and Error Budgets

These are the internal targets the on-call rotation uses. They are not a
contractual SLA unless an order form says so.

## Availability

| Surface | Target | Measurement |
|---|---|---|
| API (authenticated reads/writes) | 99.9% monthly | successful requests / total, excluding 4xx caused by the caller |
| Web | 99.9% monthly | uptime probe + error rate |
| MCP (external) | 99.5% monthly | successful `tools/call` / total |
| Connector sync | 99% of runs complete within their lease | queue age and lease expiry |

## Latency

| Path | p95 | p99 |
|---|---|---|
| CRUD API | 300 ms | 800 ms |
| Search (non-answer) | 800 ms | 2 s |
| Answer / Ask | 15 s | 90 s (hard timeout) |
| Upload accept (async processing) | 2 s | 5 s |
| MCP `tools/call` (non-answer) | 1 s | 3 s |

## Error budget

- 99.9% monthly allows ~43 minutes of full outage.
- Burn alerts: 2% of budget in 1 hour (page), 10% in 6 hours (ticket).
- A release that consumes more than 25% of the monthly budget is rolled back
  unless the owner records an exception.

## What counts as an error

- 5xx responses.
- Requests that exceed the hard timeout.
- A background job that exhausts its lease without completing.
- A connector sync that fails its provider budget/health check.

Not counted: 4xx caused by caller input, 401/403 authorization denials, and
requests cancelled by the client.

## Dashboards and alerts

- `infra/grafana` provisions the API, database, queue and connector dashboards.
- Prometheus scrapes `/api/v1/metrics` (private network).
- Tempo holds traces; every request has a request id and trace id.
- Alerts are documented in `docs/runbooks/` with a first response action.
