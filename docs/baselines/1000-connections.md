# 1,000-Connection Acceptance Load Test (M9 / Phase 9C)

**Question:** can 1,000 connected sources across 50 workspaces — one holding
500, 49 holding ~10 — sync on an hourly policy, fairly and within resources,
through a rolling restart and a real Nango proxy?

**Verdict: the full acceptance run was executed on 2026-10-09 and it FAILED its
gate.** Throughput held — every one of the 1,000 connections completed all four
hourly syncs and no job was lost — but p95 schedule lag was 327.66 s against a
300 s budget, and 500 jobs ran past the 2-minute job timeout. The failure is in
the tail, not the middle: median job duration was 0.41 s while p95 was 169.87 s.

Two things have to be read alongside that number, and neither is an excuse:

1. **The host suspended mid-run.** A 3-hour run occupied 8 h 11 m of wall clock
   (19:44 → 03:55 local) because the machine slept for roughly five hours.
   The harness measures lag as `time.Since(job.NextAttemptAt)` against a
   `timestamptz` Postgres returned — that is wall clock, with no monotonic
   component to hide a jump — and its maximum over the whole run is 372.72 s.
   A five-hour suspension would have shown up as a ~18,000 s lag on the first
   claims after resume. It does not. So the suspend did not manufacture the
   failure. It is still not a controlled measurement, and the run should be
   repeated on a host that cannot sleep before these numbers are trusted.
2. **The Nango proxy was not in the path.** This run omitted `-base`, so the
   fake provider was called directly. The proxy hop remains unmeasured — the
   original question's "through a real Nango proxy" is still unanswered.

**M9 is therefore not met**, and M10 — which is done only when M1–M9 pass — is
not met either. What follows is what was run, what it measured, and what is
still unknown.

## What was run, and what was not

| Run | Shape | Executed |
|---|---|---|
| Reduced (nightly CI shape) | 100 connections, 50 workspaces (one with 50), hourly, 10 min, 3 replicas, rolling restart every 2 min | **yes** — 2026-10-09, one dev host, numbers below |
| Full acceptance | 1,000 connections, 50 workspaces (one with 500), hourly, 3 h, 3 replicas, rolling restart | **yes** — 2026-10-09/10, one dev host, **gate FAILED**; no Nango proxy |

The earlier version of this file said the full run "needs a real cluster". That
was wrong: it runs on one dev host, and it ran. What it needs is a host that
does not suspend, and a Nango instance for the proxy hop.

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

`docker stats --no-stream breno-pg` was sampled alongside the run by an
independent loop, which is where the Postgres CPU and container-memory figures
come from; nothing inside the harness process can see the database's CPU.

## The full acceptance run — executed, failed (2026-10-09/10)

```sh
go run ./cmd/loadtest \
  -dsn "postgres://postgres:postgres@host.docker.internal:5433/breno_m9?sslmode=disable" \
  -connections 1000 -orgs 50 -big-share 0.5 -policy EveryHour -duration 3h \
  -replicas 3 -workers 8 -tenant-cap 4 -provider-cap 64 \
  -restart-every 10m -latency 200ms -pages 5 \
  -gate -min-completed-jobs 2 -json /work/.m9-report.json
```

Run on one dev host (Docker Desktop on Windows; Postgres 17 in a container
beside the harness), against a throwaway database. Note what is *absent*: there
is no `-base`, so the provider was called directly and no Nango proxy was in
the path. The workspace arithmetic: `-big-share 0.5` puts
`int(1000 × 0.5) = 500` connections in workspace 0; the remaining 500 spread
round-robin over workspaces 1–49. `-duration 3h` gives four hourly cycles
(t = 0, 1h, 2h, 3h).

| Field | Value |
|---|---:|
| connections / workspaces | 1000 / 50 (workspace 0: 500) |
| claims processed | 8,000 |
| connections synced | 1,000 / 1,000 |
| jobs, Completed / Queued | 4,000 / 500 |
| `jobs_over_timeout` | **500** |
| `stuck_running_with_lapsed_lease` | 0 |
| `min_completed_jobs_per_connection` | 4 |
| rolling restarts | 17 |
| schedule lag p50 / p95 / p99 / max (s) | 18.643 / **327.657** / 365.497 / 372.721 |
| big-workspace p95 / small-workspaces p95 / small max (s) | 350.895 / 317.634 / 323.030 |
| job duration p50 / p95 / max (s) | 0.413 / **169.867** / 227.135 |
| items ingested | 160,000 |
| fake API calls / injected errors | 8,164 / 164 |
| max due queue depth | 995 |
| goroutines baseline / steady / max | 3 / 76 / 126 |
| heap MB baseline / steady / max | 0.829 / 2.559 / 5.593 |
| Postgres CPU mean / median / p95 / max (%) | 8.33 / 3.98 / 28.05 / **129.65** |
| Postgres CPU samples over 60% / over 100% | 8 of 379 / 2 of 379 |
| container memory mean / max (MiB) | 152.1 / 162.2 |
| `-gate` | **FAIL** |

### Reading it

- **Throughput passes; the tail does not.** All 4,000 scheduled jobs
  (1,000 connections × 4 hourly cycles) completed, every connection completed
  at least four jobs, 160,000 items landed, and no job was ever left running on
  a lapsed lease. The system did the work. It did not do it inside the lag
  budget.
- **The spread, not the average, is the finding.** p50 job duration 0.41 s
  against p95 169.87 s is a 400× tail. A 500-connection workspace held to
  `-tenant-cap 4` drains its 500 simultaneous jobs four at a time, so the
  workspace's completion time is governed by the slowest jobs, not the median:
  500 jobs / 4 concurrent × 0.41 s = 51 s if every job ran at the median, but
  the p95 duration alone predicts minutes. Retry backoff after the injected
  `429`/`502`s and re-queueing across 17 rolling restarts are the plausible
  sources of that tail; this run cannot separate them, because `-keep` was not
  passed and the harness deleted its own rows when it exited, so there was no
  database left to forensically query afterwards.
- **Fairness held.** `small_workspaces_p95` (317.63 s) ≤ `big_workspace_p95`
  (350.90 s): the small workspaces were not starved by the 500-connection one,
  which is the intended direction and the criterion's intent.
- **Postgres CPU breaches at the peak, not in the body.** Median 3.98% and p95
  28.05% sit far under the 60% budget, but 8 of 379 samples exceeded 60% and 2
  exceeded 100%. The peak is real and is reported as a breach of the "< 60%"
  criterion; it is also plausibly the post-suspend catch-up burst (the two
  samples over 100% cluster rather than spread), which is exactly the kind of
  ambiguity a clean re-run would remove.
- **Memory is small.** Container memory never exceeded 162 MiB. This is the
  first run where true container memory was captured rather than Go heap alone.

## Pass criteria

| Criterion | Threshold | Field | Result | `-gate` |
|---|---|---|---|---|
| p95 schedule lag | < 5 min (300 s) | `schedule_lag_seconds.p95` | **327.657 s — FAIL** | yes |
| No sync exceeds its timeout | 0 | `jobs_over_timeout` | **500 — FAIL** | yes |
| Zero lost jobs | `stuck_running_with_lapsed_lease` = 0 and `min_completed_jobs_per_connection` ≥ 2 | those fields | 0 and 4 — **PASS** | yes |
| Small-workspace lag unaffected by the large one | `small_workspaces_p95` ≤ `big_workspace_p95` | those fields | 317.634 ≤ 350.895 — **PASS** | yes |
| Goroutines < 2× baseline | peak ≤ 2× a steady API process | `goroutines` | 126 ≤ 2 × 76 — **PASS** (judgement, not gated) | no |
| RSS < 2× baseline | peak ≤ 2× a steady API process | `docker stats` memory | 162.2 MiB peak; no steady-state baseline recorded — **unjudged** | no |
| Postgres CPU | < 60% | `docker stats` | median 3.98%, p95 28.05%, peak 129.65% — **FAIL at peak** | no |

### Why three criteria are still not gated

- **Goroutines**: the harness is one process hosting all three replicas *and*
  the fake provider's HTTP server. It samples `baseline` before any replica
  starts and `steady` once the first hourly burst has drained, so its `max` is
  a scheduling burst rather than growth. The "< 2× of a steady API process"
  bound is only meaningful against a real replica at steady state; the report
  carries baseline/steady/max for a human to judge.
- **RSS**: the report's `heap_mb` is Go heap in use, not resident set. Container
  memory for this run came from `docker stats` beside it, but there is no
  steady-state API baseline in the same units to compare against, so the bound
  is unjudged rather than passed.
- **Postgres CPU**: nothing in the harness process can see the database's CPU,
  so it is sampled externally. It is reported here but not gated, because a
  single-host dev run cannot distinguish the load from its own measurement.

## Reduced run — measured (2026-10-09)

The nightly shape, on one dev host against a throwaway database that was
dropped afterwards. The point of the reduced run is the *shape* — schedule,
tenant caps, fairness split, rolling restart — not capacity.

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

The two runs are not the same shape, and the comparison is the useful part: at
100 connections the p95 lag was 6.35 s; at 1,000 it was 327.66 s. A 10×
increase in connections bought a 52× increase in p95 lag. Whatever produces the
tail does not scale linearly with the connection count.

## Nightly CI

`.github/workflows/nightly-eval.yml`, job `load-m9-reduced`, runs exactly the
reduced command above against a service Postgres with the migrations applied,
and fails the job when `-gate` exits non-zero (p95 lag, jobs past timeout, lost
jobs, starvation, or the fairness bound). Its JSON report goes into the job
summary. The full acceptance run stays manual.

## Not measured here (honest)

- **Through a Nango proxy** — not run. This is the largest remaining gap: the
  acceptance question names it, and the harness supplies neither the Nango
  instance nor an integration fronting the fake. The proxy path's request shape
  and headers are covered by `internal/integration`
  `TestNangoConnectionSyncsThroughProxy`; no end-to-end proxy run is recorded.
- **2+ API replicas as separate processes** — run as 3 replicas, but in one
  process, so the goroutine and heap figures are the sum over replicas and the
  fake provider's server, not a real replica's footprint.
- **A host that does not sleep** — the run was suspended for ~5 hours mid-flight.
  The lag metric is wall-clock and shows no multi-hour spike, so the failure is
  not obviously an artifact, but "not obviously" is not "controlled".
- **Any database forensics** — `-keep` was not passed, so the harness removed
  its organizations and connectors on exit and there was nothing left to query.
  A re-run that wants to explain the tail should pass `-keep`.
- **The web/BFF tier** — this measures the API, scheduler and queue only.

## Regression watch

The nightly gate fails the build on a violated criterion; that is the floor. The
full acceptance run should be repeated — on a host that cannot sleep, with
`-keep`, and with `-base` pointed at a real Nango proxy — and its numbers
appended here with the date. Until that run passes, the 1,000-connection claim
is **not** established: this one completed its work outside the lag budget.
