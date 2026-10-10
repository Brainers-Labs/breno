# On-Call Runbook

Each section corresponds to an alert in
`infra/monitoring/prometheus/rules/brainers_alerts.yml`. Alerts link here via
their `runbook` annotation.

## SLOs

| SLI | Recording rule | Objective |
|-----|----------------|-----------|
| Availability | `brainers:http_error_ratio5m` | 5xx ratio < 1% (alert at 5%) |
| Latency | `brainers:http_latency_p95_5m` | p95 < 1.5s |
| RAG latency | `brainers:rag_generate_p95_5m` | generate-stage p95 < 10s (alert at 10s/10m) |
| Ingestion freshness | `brainers:ingestion_backlog_queued` | captured knowledge indexed within 15 min |
| Sync lag | `brainers:sync_schedule_lag_p95_5m` | due → claimed p95 < 5 min (alert at 60s/15m) |

Traces are the second half of the picture: the API exports OTLP to Tempo
(`OTEL_EXPORTER_OTLP_ENDPOINT`, `infra/monitoring/tempo/tempo.yml`) and every
log line carrying a span gains a `trace_id`, so an alert's route or job can be
followed stage by stage (`rag.ask` → `rag.analyze` → `rag.retrieve` →
`rag.rank` → `rag.context` → `rag.generate`, `llm.generate`, `connector.sync`,
ingestion) in Grafana → Explore → Tempo. An unconfigured endpoint makes tracing
a no-op; neither the spans nor the log attribute appear.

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

## AskLatencyHigh

**Meaning:** the answer-generation stage's p95 is above 10s for 10 minutes —
the latency SLO for Ask Brain is breached.
**Check:** the ask trace in Tempo for the slow stage (`rag.generate` versus
`rag.retrieve`): a slow retrieve is a database problem, a slow generate is the
model provider. `company_brain_rag_stage_duration_seconds` by `stage` shows
which stage moved without opening a trace.
**Mitigate:** the model router already fails over between configured providers;
if retrieval is the slow stage, check Postgres/pgvector load and the HNSW
index.

## IngestionBacklogHigh

**Meaning:** more than 500 processing jobs have sat queued for 15 minutes —
captured knowledge is not being indexed inside the 15-minute freshness
objective, even though the API is accepting it.
**Check:** `company_brain_ingestion_backlog{state="queued"}` and
`{state="processing"}`; whether pipeline workers are alive and how long they
take (`company_brain_ingestion_jobs_finished_total` by `outcome`); model
provider latency, since enrichment calls dominate a run.
**Mitigate:** scale the API replicas (workers are bounded per replica);
if runs are slow rather than absent, check the provider.

## IngestionFailureRate

**Meaning:** pipeline runs are failing faster than 0.1/s over 15 minutes —
knowledge is being dropped, not merely delayed. **Treat as critical.**
**Check:** the failure reason in the job rows and the `ai pipeline failed` log
lines (each carries the `job_id` and now a `trace_id`);
`company_brain_ingestion_jobs_finished_total{outcome="failed"}`.
**Mitigate:** a bad extractor or a provider outage. Failed jobs are retried
with backoff and are visible with their reason in the Knowledge list, so
nothing is lost silently — fix the cause and use Retry.

## SyncFailureRate

**Meaning:** a provider's sync batches are failing faster than 0.1/s over 15
minutes — that source has stopped delivering knowledge.
**Check:** `company_brain_connector_sync_failures_total` by `provider` and
`class` (permanent versus transient); the connection's activity drawer shows
the per-kind errors and the last successful sync.
**Mitigate:** expired credentials show Reconnect on the connection — use it; a
permanent provider error needs a fix on the provider side; transient failures
back off on their own.

## SyncLeaseChurn

**Meaning:** sync leases are being reaped — workers are dying or timing out
mid-batch, so the same work is being redone.
**Check:** `company_brain_connector_sync_leases_reaped_total`; OOM kills and
restarts in the API logs; job durations against the per-job timeout.
**Mitigate:** raise the worker memory/limits if the pod is being OOM-killed;
if a single provider's batches are simply too slow, lower its batch size.

## SyncScheduleLagHigh

**Meaning:** the p95 delay from a connection becoming due to a worker claiming
it is above 60 seconds for 15 minutes — roughly three to four scheduler ticks
late, and on the way to the 5-minute objective.
**Check:** `brainers:sync_schedule_lag_p95_5m`; queue depth by state
(`company_brain_connector_sync_queue_depth`); how many workers are running per
replica.
**Mitigate:** add replicas (the queue is claimed with SKIP LOCKED, so more
workers only help), or check whether one tenant's cap is starving the rest —
fairness is round-robin by tenant.

## SyncQueueDepthHigh

**Meaning:** more than 200 jobs have been in the `due` state for 15 minutes.
The scheduler enqueues up to 500 due connections per 15-second tick against a
bounded worker pool, so a spike right after a tick is normal; a depth that
stays high means the pool never drains between ticks.
**Check:** `company_brain_connector_sync_queue_depth{state="due"}`;
`company_brain_connector_sync_active_workers` against the configured pool size
(`SYNC_WORKERS`, default 8); job durations
(`company_brain_connector_sync_batch_duration_seconds`).
**Mitigate:** scale replicas; if only one provider is queued, it is slow
rather than the pool being small — check that provider's latency.
