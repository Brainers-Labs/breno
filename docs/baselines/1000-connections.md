# 1,000-Connection Acceptance Load Test (M9 / Phase 9C)

**Question:** can 1,000 connected sources across 50 workspaces — one holding
500, 49 holding ~10 — sync on an hourly policy, fairly and within resources,
through a rolling restart and a real Nango proxy?

**Verdict: the harness supports the full shape, but the full run has NOT been
executed.** Every number in the "full acceptance run" section below is a
threshold, not a measurement. The only measured numbers are the reduced run
(100 connections, 10 minutes) in the next section, on one dev host.

## What was run, and what was not

| Run | Shape | Executed |
|---|---|---|
| Reduced (nightly CI shape) | 100 connections, 50 workspaces (one with 50), hourly, 10 min, 3 replicas, rolling restart every 2 min | **yes** — 2026-10-09, one dev host, numbers below |
| Full acceptance | 1,000 connections, 50 workspaces (one with 500), hourly, ≥ 3 h, 3 replicas, rolling restart, through Nango, with DB CPU | **no** — needs a real cluster (see "Not measured here") |

## Method

`apps/api/cmd/loadtest` (see its README) seeds the connections and workspaces
into a throwaway Postgres and runs `R` simulated API replicas — each the real
scheduler (`connector/scheduler`) and a bounded worker pool
(`application.WorkerPool`) over the real Postgres queue
(`infrastructure.PGQueue`), exactly as the API runs them — against an
in-process fake provider that fails a share of calls with `429`/`502`. It
records schedule lag per claim (split large-workspace vs small), job duration,
job states, jobs that ran past `-job-timeout`, jobs left `Running` on a lapsed
lease, the fewest jobs any one connection completed, goroutines and Go heap,
and queue depth. `-gate` turns the pass criteria the harness can observe into a
non-zero exit, so the nightly job fails instead of recording a regression.

## The full acceptance run

```sh
# a throwaway Postgres with the migrations applied (see
# apps/api/cmd/loadtest/README.md), and a Nango integration whose provider base
# URL fronts the fake — the harness supplies neither.
export DSN="postgres://postgres:postgres@localhost:5433/breno_m9?sslmode=disable"

CGO_ENABLED=0 go run ./cmd/loadtest \
  -dsn "$DSN" \
  -connections 1000 -orgs 50 -big-share 0.5 \
  -policy EveryHour -duration 3h \
  -replicas 3 -workers 8 -tenant-cap 4 -provider-cap 64 \
  -restart-every 10m -latency 200ms -pages 5 \
  -base "https://<nango-host>/proxy/<integration>" \
  -gate -min-completed-jobs 2 -json m9.json
```

The workspace arithmetic: `-big-share 0.5` puts `int(1000 × 0.5) = 500`
connections in workspace 0; the remaining 500 spread round-robin over
workspaces 1–49 — 10 workspaces with 11 and 39 with 10. `-duration 3h` gives
four hourly cycles (t = 0, 1h, 2h, 3h), so `-min-completed-jobs 2` is
comfortably reachable.

`-base` is only the proxy prefix. What it does not supply, because it is not
the harness's: the Nango integration (its provider base URL must front the fake
server — Nango refuses loopback base URLs) and its proxy headers
(`Authorization`, `Connection-Id`, `Provider-Config-Key`) where required. The
proxy path's request shape and headers are covered by `internal/integration`
`TestNangoConnectionSyncsThroughProxy`; no proxy run is recorded here.

## Pass criteria

| Criterion | Threshold | Field | `-gate` |
|---|---|---|---|
| p95 schedule lag | < 5 min (300 s) | `schedule_lag_seconds.p95` | yes (`-max-lag`, default 5m) |
| No sync exceeds its timeout | 0 | `jobs_over_timeout` | yes |
| Zero lost jobs | `stuck_running_with_lapsed_lease` = 0, `min_completed_jobs_per_connection` ≥ 2 | those fields | yes (`-min-completed-jobs`) |
| Small-workspace lag unaffected by the large one | `small_workspaces_p95` ≤ `big_workspace_p95` | those fields | yes |
| Goroutines < 2× baseline | peak ≤ 2× a steady API process | `goroutines` | **no** — see below |
| RSS < 2× baseline | peak ≤ 2× a steady API process | — | **no** — see below |
| Postgres CPU | < 60% | `pg_stat_statements` + container metrics | **no** — see below |

### Why three criteria are not gated

- **RSS**: the report's `heap_mb` is Go heap in use (`runtime.MemStats`
  `HeapAlloc`), not resident set. True RSS needs the container's `docker stats`
  or cgroup `memory.current`, sampled while the run is live.
- **Goroutines**: the harness is one process hosting all three replicas *and*
  the fake provider's HTTP server. It samples `baseline` before any replica
  starts and `steady` once the first hourly burst has drained, so its `max` is
  that one-off scheduling burst, not growth — the 100-connection run below
  peaked at 71 goroutines against a 38 steady. The "< 2× of a steady API
  process" bound is only meaningful measured against a real replica at steady
  state; the report carries baseline/steady/max for a human to judge.
- **Postgres CPU**: nothing in this process can see the database's CPU. Sample
  `docker stats <postgres>` or the cgroup while the run is live.

## Reduced run — measured (2026-10-09)

The nightly shape, on one dev host (Docker Desktop on Windows; Postgres 17 in a
container, the harness beside it) against a throwaway database that was dropped
afterwards. The point of the reduced run is the *shape* — schedule, tenant caps,
fairness split, rolling restart — not capacity.

```sh
CGO_ENABLED=0 go run ./cmd/loadtest \
  -dsn "postgres://postgres:postgres@localhost:5433/breno_loadtest?sslmode=disable" \
  -connections 100 -orgs 50 -big-share 0.5 -policy EveryHour \
  -duration 10m -replicas 3 -workers 8 -tenant-cap 4 -provider-cap 64 \
  -restart-every 2m -min-completed-jobs 1 \
  -gate -json reduced.json
```

| Field | Value |
|---|---:|
| connections / workspaces | 100 / 50 (workspace 0: 50) |
| claims processed | 300 |
| connections synced | 100 / 100 |
| jobs, Completed | 100 |
| `min_completed_jobs_per_connection` | 1 |
| `jobs_over_timeout` | 0 |
| `stuck_running_with_lapsed_lease` | 0 |
| rolling restarts | 4 |
| schedule lag p50 / p95 / p99 / max (s) | 1.529 / 6.349 / 7.042 / 7.180 |
| big-workspace p95 / small-workspaces p95 / small max (s) | 6.781 / 1.774 / 2.064 |
| job duration p50 / p95 / max (s) | 3.665 / 5.816 / 7.608 |
| items ingested | 6,000 |
| fake API calls / injected errors | 303 / 3 |
| max due queue depth | 94 |
| goroutines baseline / steady / max | 3 / 38 / 71 |
| heap MB baseline / steady / max | 0.631 / 2.719 / 4.068 |
| `-gate` | **PASS** |

Reading it: all four enforceable criteria pass with room. The large workspace's
p95 lag (6.78 s) is above the small workspaces' (1.77 s) — `-tenant-cap 4` holds
the 50-connection workspace to four concurrent jobs while the small workspaces
see no contention, which is the intended direction. With an hourly policy over
10 minutes every connection syncs once (a 3-page backfill), so
`min_completed_jobs_per_connection` is 1, not the ≥ 2 the full run needs. One
run left a single `organizations` row behind (the harness's cleanup ignores
errors); run against a throwaway database and drop it, as the README instructs.

## Nightly CI

`.github/workflows/nightly-eval.yml`, job `load-m9-reduced`, runs exactly the
command above against a service Postgres with the migrations applied, and fails
the job when `-gate` exits non-zero (p95 lag, jobs past timeout, lost jobs,
starvation, or the fairness bound). Its JSON report goes into the job summary.
The full acceptance run stays manual.

## Not measured here (honest)

- **1,000 connections and ≥ 3 hours** — not run. The reduced run confirms the
  seed arithmetic through the harness itself (`workspace 0: 50` of 50); the
  1,000/500 split is the same code path, so the shape is supported — but the
  shape is not the run.
- **Through a Nango proxy** — not run; needs a Nango instance and an
  integration fronting the fake (see above).
- **2+ API replicas as separate processes** — run as 3 replicas, but in one
  process, so the goroutine and heap figures are the sum over replicas and the
  fake provider's server, not a real replica's footprint.
- **Postgres CPU < 60%** and **true RSS** — not captured; both need the live
  cluster (see "Why three criteria are not gated").

## Regression watch

The nightly gate fails the build on a violated criterion; that is the floor. A
full acceptance run is re-run whenever the queue, scheduler, worker pool, caps
or Nango change, and its numbers appended here with the date. Until then the
1,000-connection claim rests on the harness's supported shape, not on a
measurement.
