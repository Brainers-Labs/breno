# Nango at scale (running the connection layer with 2+ replicas)

Self-hosted Nango backs every third-party connection Breno has (ADR-015):
OAuth and API-key handshakes, token storage and refresh, the Connect UI, and
the proxy the API calls providers through. This note covers how it runs in
production — how many replicas, what Nango's own documentation does and does
not guarantee, how its database and Redis are sized and backed up, and what a
restore actually requires. The manifests are `infra/k8s/nango.yaml` and
`infra/k8s/pdb.yaml`; the dev stack is `infra/docker/nango/docker-compose.yml`.

## Why ingestion depends on Nango

Native connectors (GitHub, Slack, Google Drive, Notion, Linear, Jira, Gmail)
sync through Nango's proxy: `nango.ProxyTransport` turns an ordinary provider
API call into a proxy call for one connection and Nango injects the stored
credential. Breno never holds the third-party token. So if Nango is
unreachable, new syncs fail, inbound OAuth callbacks (`/oauth/callback`) fail,
and the Connect UI cannot complete a connection. The API reaches Nango
in-cluster at `NANGO_SERVER_URL=http://nango-service:3003`
(`deployment-api.yaml`); browsers reach it at the public host through the
Ingress. Nango's own Postgres and Redis are separate from Breno's, so a Nango
outage never takes the rest of the platform with it — but it does stop
ingestion.

## Replicas: how many, and why

Production runs **two** (`nango.yaml`, `replicas: 2`) behind the
`nango-service` ClusterIP, with:

- `strategy: RollingUpdate` (`maxSurge: 1`, `maxUnavailable: 0`) and
  `minReadySeconds: 10`, matching `deployment-api.yaml`, so a rollout always
  keeps a ready replica serving;
- a `PodDisruptionBudget` (`brainers-nango-pdb`, `minAvailable: 1`) so a node
  drain or cluster upgrade leaves one replica up;
- `readinessProbe` on `/ready` (503 until the server has reached its database,
  and during shutdown) and `livenessProbe` on `/health` (a static 200). A
  replica that is not ready is removed from the Service's endpoints and stops
  receiving traffic.

The Service selects every replica by `app: nango`, so both the API's in-cluster
calls and the Ingress's browser/Connect traffic are load-balanced across them.
Nango calls are stateless per request (a bearer key plus `Connection-Id` /
`Provider-Config-Key` headers, no cookies), so the default round-robin needs no
`sessionAffinity`. Both replicas share the same Postgres and Redis, which is
where any cross-request state lives.

Each replica is sized to carry the whole proxy/auth load on its own, because a
rollout or a drained node can leave one replica serving: limits `1` CPU /
`1536Mi`, requests `500m` / `768Mi`. Nango's own docs size its larger
multi-service topology (which this all-in-one image bundles) at 1 CPU / 2 GB
per service; the free edition runs auth and proxy only, so it needs less.

## What Nango guarantees under active-active — verified, and not

**What the public documentation says: nothing about replicas.** Neither the
self-hosting page (<https://docs.nango.dev/docs/guides/platform/self-hosting/self-hosting>)
nor the self-managed configuration reference
(<https://docs.nango.dev/docs/guides/platform/self-hosting/self-managed>)
states a replica count, leader election, or an active-active guarantee for the
self-hosted server. The only scaling statements are that the default
configuration handles "1M+ sync/action executions per day", that the Runner and
Postgres are the bottlenecks, and that autoscaling is "not out of the box".
There is **no documented environment flag to disable the scheduler or task
processing on a replica** — the only serve/disable switch in the configuration
reference is `FLAG_SERVE_CONNECT_UI`, for the UI. So the docs neither bless nor
forbid two replicas; they are silent.

**What the code shows (the mitigation we rely on).** Reading the pinned
release's source, the background work is written for multiple concurrent
instances:

- the scheduler daemons (scheduling, expiring, cleaning) each acquire a
  per-tick Postgres transaction lock —
  `SELECT pg_try_advisory_xact_lock(...)` — with the literal intent "prevent
  multiple instances from scheduling/expiring/cleaning at the same time"
  (`packages/scheduler/lib/daemons/scheduling/scheduling.daemon.ts`,
  `.../expiring/expiring.daemon.ts`, `.../cleaning/cleaning.daemon.ts`). If a
  replica does not get the lock it waits and retries; it does not duplicate the
  tick.
- the server's connection-refresh cron
  (`packages/server/lib/crons/refreshConnections.ts`, `CRON_REFRESH_CONNECTIONS_EVERY_MIN`,
  default 10 minutes) takes a distributed lock (`lock:connectionCheck:cron`) and
  logs "Could not acquire lock, skipping" if another replica holds it. This is
  the token/credential refresh path the old single-replica comment worried
  about; it is replica-safe by design.

**What the vendor's own deployment implies.** Nango's official Helm chart
(<https://nangohq.github.io/nango-helm-charts/charts/nango/>) ships the server
with an HPA whose minimum is 6 replicas (jobs 3, orchestrator 2, persist 6) and
a PodDisruptionBudget enabled by default — the vendor expects these components
to run active-active.

**What was historically unsafe, and is not any more.** Issue #1295
(<https://github.com/NangoHQ/nango/issues/1295>, Nov 2023) recorded that the
server could not scale horizontally because secret keys and WebSocket sessions
were stored locally in the process. It was closed as completed on 2023-12-04,
long before the pinned image. (The exact release that shipped the fix is not
stated in the issue; it was moved to an internal tracker.)

**What we could not verify, and are not claiming:**

- The all-in-one `nango-server` image bundles the server with the orchestrator,
  jobs and runner. We did **not** confirm that the *free* edition starts the
  sync daemons at all — the free edition is documented as Auth + Proxy only
  (no syncs, actions, triggers, webhooks, MCP, RBAC/MFA/audit), so those
  daemons may not even be in play.
- We did **not** trace whether two concurrent *on-demand* token refreshes for
  one connection (triggered by two simultaneous proxy calls that find the token
  expired) are serialised. The background refresh cron is locked; this lazy
  path is a different one.

Practical stance: two replicas are used, the safety we rely on is the advisory
and distributed locking above, and if an unexplained double-refresh or
duplicate-schedule symptom ever appears, this is the reasoning to revisit —
starting with pinning to a single replica again.

**Version note.** The image is pinned to `nangohq/nango-server:hosted-0.71.10`
(latest at the time of writing is `hosted-0.71.12`; see
<https://hub.docker.com/r/nangohq/nango-server/tags>). Nango's public docs are
for the current release, not a 0.71.10 selector, so the code citations above are
from the repository at `master` and were reasoned about against this image;
treat a version bump as a reason to re-check the daemon locking.

## Nango's Postgres and Redis: sizing and backup

Nango keeps its **own** Postgres (encrypted credentials — the token store) and
its **own** Redis (distributed locks, cached state). Neither is Breno's
`company_brain` Postgres or Breno's Redis. Both are managed/out-of-cluster; the
Deployment points at them through `brainers-nango-secrets`
(`NANGO_DB_*`, `RECORDS_DATABASE_URL`, `NANGO_REDIS_URL`).

Requirements to hold the deployment to:

- **Postgres:** persistent, TLS-required, backed up (below). The token rows are
  small, but they are the whole point of Nango and every connection is
  unrecoverable without them. Nango is **incompatible with connection poolers
  using `pool_mode=transaction`** — use session pooling or no pooler. If sync
  records are ever moved to a dedicated database (`RECORDS_DATABASE_URL`), that
  database needs its own backup too.
- **Redis:** reachable from every replica and durable enough to hold the
  refresh cron's lock for its duration (the lock TTL is the cron interval).
  Nango's locking uses the configured key-value store, so Redis is not
  optional. Redis holds no owner data: it is not backed up — it rebuilds.

**Backup.** `infra/k8s/cronjob-nango-backup.yaml` dumps Nango's Postgres hourly
(`30 * * * *`, clear of the Breno dump), custom format, to the same
object-storage destination pattern as `cronjob-backup.yaml`. That gives Nango an
RPO ≤ 1h, matching Breno's. It is a separate file and a separate secret from the
Breno backup on purpose: different database, different restore story.

## Restore — the encryption key is the whole thing

`NANGO_ENCRYPTION_KEY` encrypts the stored connection credentials and can never
change once set. **Restoring Nango's database without the same
`NANGO_ENCRYPTION_KEY` restores nothing usable:** the rows come back, but every
token in them stays unreadable, and every connection has to be made again by
hand. The key lives only in `brainers-nango-secrets`; back the secret up with
the same care as the database, and treat key loss as equivalent to database
loss.

To restore:

1. Restore the latest `nango-*.dump` into a fresh Nango Postgres (custom format:
   `pg_restore -d "$NANGO_DB_NAME" nango-<stamp>.dump`).
2. Point `brainers-nango-secrets` at it, with the **same**
   `NANGO_ENCRYPTION_KEY` as when the dump was taken.
3. Roll the Deployment and check `/ready` on each replica.

Redis is not restored; it comes back empty and the replicas re-populate locks
and caches.

## Commands to scale and verify

```bash
# Scale (the manifest default is already 2; this is for a manual change).
kubectl -n brainers-prod scale deploy/nango-server --replicas=2
kubectl -n brainers-prod rollout status deploy/nango-server

# Both replicas Running and Ready.
kubectl -n brainers-prod get pods -l app=nango

# The Service has both replicas as endpoints (this is what load-balances the
# API's in-cluster NANGO_SERVER_URL and the Ingress).
kubectl -n brainers-prod get endpoints nango-service

# Readiness/liveness of one replica, as the kubelet sees them.
kubectl -n brainers-prod describe pod -l app=nango | grep -A3 -e Readiness -e Liveness

# Run the Nango backup on demand and read its logs.
kubectl -n brainers-prod create job --from=cronjob/brainers-nango-backup nango-backup-manual
kubectl -n brainers-prod logs job/nango-backup-manual
```

The integration reconcile sweep (`internal/bootstrap/bootstrap.go`) is the slow
safety net for connection state: it runs on the leader every
`INTEGRATIONS_RECONCILE_INTERVAL` (default 1h), reflecting connections removed
or broken in Nango. It was reduced from 15 minutes in 9B because the Nango auth
webhook is the fast path; the sweep only has to catch what the webhook misses.

## Auth webhooks

`POST {API}/api/v1/integrations/nango/webhook` (`internal/integrations/nango_webhook.go`)
receives Nango's auth deliveries — a connection created, refreshed, or a token
refresh that failed — records the connection's state immediately, and queues the
connection's first sync. Without it a connection the user has just authorized
looks missing until the hourly sweep, and one whose refresh failed keeps
looking healthy.

Configure it in Nango (dashboard → Environment settings → Webhooks, or the
environment API) as the environment's webhook URL. Nango delivers every webhook
type to that one URL; the endpoint acknowledges the ones it does not handle
(`sync`, `forward`) so they are not retried, and acts only on `type: "auth"`.

- Signature: Nango signs each delivery with the environment's secret key, so
  `NANGO_SECRET_KEY` is normally the only configuration. `NANGO_WEBHOOK_SECRET`
  overrides it if you sign with a different key. **With no key configured the
  endpoint refuses every delivery** — it is never an open door.
- Both signing schemes Nango has shipped are accepted: HMAC-SHA256 of the body
  in `X-Nango-Hmac-Sha256`, and the older `sha256(secret || body)` in
  `X-Nango-Signature`. Which one arrives depends on the Nango version, not on
  anything the operator chose, and a rejected delivery is a connection that
  stays wrong until the sweep.
- Routing: the delivery names a connection id, never a workspace. The connect
  flow records the connection in `connector_webhook_routes` — provider `nango`,
  route key `<provider-config-key>/<connection-id>` — in the same statement that
  creates the connector (`Repository.Upsert`), and the endpoint resolves the
  workspace through that table. A delivery that resolves to nothing is
  acknowledged and logged, not failed: the route may simply not be written yet,
  and the sweep is the backstop.
- What it does *not* cover: connection deletion in Nango, and any change made
  while the endpoint is unreachable. Both are the sweep's job.

```sh
# Is the webhook reachable and refusing unsigned deliveries? (401 is correct.)
curl -s -o /dev/null -w '%{http_code}\n' -X POST "$API/api/v1/integrations/nango/webhook" -d '{}'

# What has Nango delivered? Nango logs each delivery and its response.
kubectl -n brainers-prod logs deploy/nango --tail=200 | grep -i webhook
```
