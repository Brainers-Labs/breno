# Connector sync load test (M9)

`cmd/loadtest` drives the durable connector sync queue the way the API runs it
— every simulated replica runs the scheduler (`connector/scheduler`) and a
bounded worker pool (`application.WorkerPool`) over the same Postgres queue
(`infrastructure.PGQueue`) — against a fake provider HTTP API, and reports:

| Field | Meaning |
|---|---|
| `schedule_lag_seconds` | due time → claimed by a worker, per claim: p50/p95/p99/max, and p95 for the large workspace vs the small ones (fairness) |
| `job_duration_seconds` | first claim → final state, per job (a backfill spans several batches) |
| `jobs_by_state` | final/queued job states of the seeded workspaces |
| `stuck_running_with_lapsed_lease` | jobs a dead worker left behind and nobody recovered — must be 0 |
| `jobs_over_timeout` | jobs that ran longer than `-job-timeout` — must be 0 |
| `min_completed_jobs_per_connection` | every connection kept syncing (no starvation, no lost jobs) |
| `goroutines`, `heap_mb` | the harness process (all replicas share it): `baseline` before any replica started, `steady` once replicas have warmed up, `max` over the run |
| `max_due_queue_depth` | the most due-but-unclaimed jobs seen |
| `gate` | present with `-gate`: whether the pass criteria below hold and, if not, which failed |

The fake provider serves `GET /items?conn=…&page=N` after `-latency`, failing
`-error-rate` of calls with `429 Retry-After: 2` or `502`. A connection's
first sync drains `-pages` pages, one batch each (`HasMore`), later syncs read
one page. Items go to a counting sink: this measures scheduling, the queue and
provider I/O — not the ingestion pipeline (embedding/extraction), which has
its own worker pool.

## Run

Use a **throwaway** database (the harness seeds workspaces and, unless
`-keep`, deletes them afterwards):

```sh
export PGPASSWORD=postgres
DB=breno_load_$(date +%s)
psql -h localhost -p 5433 -U postgres -c "CREATE DATABASE $DB"
for f in migrations/postgres/*.sql; do
  psql -h localhost -p 5433 -U postgres -d $DB -v ON_ERROR_STOP=1 -1 -q -f "$f"
done

cd apps/api
CGO_ENABLED=0 go run ./cmd/loadtest \
  -dsn "postgres://postgres:postgres@localhost:5433/$DB?sslmode=disable" \
  -connections 100 -orgs 10 -duration 3m -restart-every 45s

psql -h localhost -p 5433 -U postgres -c "DROP DATABASE $DB"
```

### The M9 shape: 1,000 connections

M9's acceptance run is 1,000 connections across 50 workspaces — one with 500,
49 with ~10 — on an hourly policy, with a rolling restart:

```sh
CGO_ENABLED=0 go run ./cmd/loadtest -dsn "$DSN" \
  -connections 1000 -orgs 50 -big-share 0.5 \
  -policy EveryHour -duration 3h \
  -replicas 3 -workers 8 -tenant-cap 4 -provider-cap 64 \
  -restart-every 10m -latency 200ms -pages 5 \
  -gate -min-completed-jobs 2 -json m9.json
```

`-big-share 0.5` puts `int(1000 * 0.5) = 500` connections in workspace 0 and
spreads the remaining 500 round-robin over workspaces 1–49 — 10 workspaces with
11 and 39 with 10. `-min-completed-jobs 2` needs at least two hourly cycles
(`-duration 3h` gives four: t=0, 1h, 2h, 3h).

Pass criteria (M9): `schedule_lag_seconds.p95` < 300, `jobs_over_timeout` = 0,
`stuck_running_with_lapsed_lease` = 0, every connection synced at least twice
(`min_completed_jobs_per_connection` ≥ 2), `small_workspaces_p95` not above the
large workspace's, goroutines/heap within 2× baseline of a steady API process.
`-gate` enforces the ones the harness can observe — p95 lag (`-max-lag`, default
5m), `jobs_over_timeout`, `stuck_running_with_lapsed_lease`,
`min_completed_jobs_per_connection`, and the small-vs-large fairness bound — and
exits non-zero listing the failures; the report then carries a `gate` block.

Three criteria `-gate` deliberately does not check, because this process is not
the product: **true RSS** (the report's `heap_mb` is Go heap in use, not
resident set) and **goroutines < 2× baseline** (the harness hosts the replicas
*and* the fake provider's HTTP server, so `max` is the one-off scheduling burst
against a post-burst `steady`, not a steady loaded API process). Watch database
CPU separately too (e.g. `docker stats cb-postgres` or `pg_stat_statements`); it
must stay under 60%. All three are the operator's to capture on the real cluster.

For a quicker, harsher run, compress the schedule with `-policy EveryMinute`
(1,000 connections then sync 60× more often than hourly).

Flags: `-connections -orgs -big-share -policy -duration -replicas -workers
-tenant-cap -provider-cap -tick -latency -pages -per-page -error-rate
-restart-every -job-timeout -keep -quiet -json -base -gate -max-lag
-min-completed-jobs` (see `-h`).

### Pointing the harness at a Nango proxy (`-base`)

By default the fake provider is called directly, at its in-process `httptest`
URL. `-base` overrides that base URL, so the harness can be aimed at a Nango
proxy in front of the fake:

```sh
go run ./cmd/loadtest -dsn "$DSN" -connections 100 \
  -base https://nango.example.com/proxy/loadfake
```

The fake provider needs no change for this: it answers any path and ignores
request headers, so it serves the `/items` path the proxy strips its
`/proxy/<integration>` prefix down to, and the `conn`/`page` query it reads
survives the hop (Nango forwards path and query unchanged). Two things are the
operator's to supply, not the harness's:

- a Nango integration whose provider base URL is the fake server and a
  connection to proxy through. `-base` is only the proxy prefix; the
  integration, its base URL (Nango refuses private/loopback base URLs) and the
  connection live in Nango.
- Nango's proxy headers — `Authorization: Bearer <secret key>`,
  `Connection-Id`, `Provider-Config-Key` — where the proxy requires them (see
  `internal/integration` `TestNangoConnectionSyncsThroughProxy`, which asserts
  them). The harness's plain client does not set them.

So `-base` makes the harness pointable at a proxy, but no proxy run is recorded
here yet: the M9 baseline numbers were all measured with the fake called
directly and still predate this. The proxy path's request shape and headers are
covered by the integration test above.

Not covered here: replicas share one process, so "goroutines/memory" is the
sum over replicas.
