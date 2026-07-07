# On-Call Runbook

Each section corresponds to an alert in
`infra/monitoring/prometheus/rules/brainers_alerts.yml`. Alerts link here via
their `runbook` annotation.

## SLOs

| SLI | Recording rule | Objective |
|-----|----------------|-----------|
| Availability | `brainers:http_error_ratio5m` | 5xx ratio < 1% (alert at 5%) |
| Latency | `brainers:http_latency_p95_5m` | p95 < 1.5s |
| RAG latency | `brainers:rag_generate_p95_5m` | tracked; no hard objective yet |

## HighErrorRate

**Meaning:** >5% of HTTP responses are 5xx over 5 minutes.
**Check:** `company_brain_http_requests_total{status=~"5.."}` by `route` to
find the failing endpoint; API logs for stack traces; `/api/v1/health/deep`
for a failed dependency (Postgres/Neo4j/Redis).
**Common causes:** a database outage, a model-provider outage (RAG routes), a
bad deploy. **Mitigate:** roll back the last deploy; if a dependency is down,
follow its recovery; the model router already fails over if Anthropic is
configured.

## HighLatencyP95

**Meaning:** p95 request latency > 1.5s for 10 minutes.
**Check:** `brainers:rag_generate_p95_5m` (LLM slowness dominates RAG),
`company_brain_events_queue_depth` (bus backpressure), DB slow queries.
**Mitigate:** scale replicas (HPA should react); check the model provider.

## AuditWriteFailures

**Meaning:** audit/trust/provenance records are failing to persist — a
tamper-evidence and compliance gap. **Treat as critical.**
**Check:** `company_brain_audit_write_failures_total` by `record`; Postgres
health and disk; the specific failing insert in logs.
**Mitigate:** restore DB writes; the records that failed are logged, so they
can be reconstructed from logs if needed.

## EventQueueSaturating

**Meaning:** an in-process event bus channel is > 800/1000 buffered —
subscribers are falling behind and publishers will soon block.
**Check:** which `channel` label; slow subscribers (memory/learning).
**Mitigate:** scale out (leader-elected work is safe); if persistent, the
transactional outbox dispatcher is the durable path — verify it is draining.

## AgentTasksRejected

**Meaning:** the orchestrator's bounded queue is full and shedding tasks
(HTTP 429 to callers).
**Check:** `company_brain_agent_task_queue_depth`; long-running agents.
**Mitigate:** scale replicas; investigate stuck tasks.

## RAGErrorSpike

**Meaning:** >10% of RAG queries error over 10 minutes.
**Check:** model-provider health; embedding provider (mock-embedding banner
should have fired at boot if unkeyed); Postgres/pgvector.
**Mitigate:** provider failover; restore retrieval dependencies.

## WebhookRejectionSpike

**Meaning:** webhook signature rejections are spiking — possible attack or a
rotated/misconfigured provider secret.
**Check:** `company_brain_connector_webhooks_total{result="rejected"}` by
`provider`; the provider's configured `WEBHOOK_SECRET_<PROVIDER>`.
**Mitigate:** if legitimate, rotate/fix the secret; if an attack, the requests
are already rejected and IP-rate-limited.
