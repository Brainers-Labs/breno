# Deploying the API and its backend on one host

> The step-by-step list of what only you can do (accounts, DNS, keys) is [go-live-checklist.md](go-live-checklist.md).

Everything the product needs behind the web app, on a single Linux server with Docker:

| Piece | What it is |
|---|---|
| API | the Go service (`apps/api`), built from this repository |
| Postgres + pgvector | relational data, vectors, the coin ledger; TLS on |
| Neo4j | the knowledge graph; TLS on |
| Redis | cache and counters; password protected |
| MinIO | S3-compatible storage for uploads and export archives, only when `S3_ENDPOINT` is empty (otherwise use R2/S3) |
| Caddy | HTTPS for the API's domain (and Nango's), with certificates it obtains and renews itself |
| Nango (optional) | OAuth and token storage for Slack, Drive, GitHub and the other sources; its own Postgres and Redis |

The files are in [`infra/deploy/`](../../infra/deploy). `deploy.sh` is the one command for
the host. The stack was brought up from nothing in production mode (`APP_ENV=production`, row-level
security enforced, the API connecting as a non-superuser role, TLS to Postgres and Neo4j) and the
billing path was exercised against it (see "What was verified" at the end).

Only the API and its data live here. The web app and the landing site stay on Vercel and reach this
API over HTTPS.

## What you need

- **A server**: Ubuntu 22.04 or 24.04, **2 vCPU and 4 GB RAM at least** (Neo4j, Postgres and the API
  share it), 40 GB disk. On AWS: a `t3.medium` EC2 instance or a 4 GB Lightsail plan.
- **A domain name for the API**, e.g. `api.breno.ng`, with an **A record pointing at the server's public IP**.
- **Open ports 80 and 443** (and 22 for you). Nothing else: Postgres, Neo4j, Redis and MinIO are not published.
- **One model key** (Gemini, Qwen, OpenAI or Anthropic). Production refuses to start without one.
- Later, **Paystack's secret key**. The module is fully working and simply waits for it.

## 1. Prepare the server (once)

```bash
sudo apt-get update && sudo apt-get install -y ca-certificates curl git openssl
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker "$USER"      # log out and back in
git clone https://github.com/Brainers-Labs/Brainers.git breno && cd breno/infra/deploy
```

The repository is private, so clone with a deploy key or `gh auth login`.

## 2. Create the configuration (once)

```bash
./deploy.sh init          # writes .env with fresh secrets, mode 600
nano .env
```

Fill in: `API_DOMAIN`, `FRONTEND_URL` (`https://app.breno.ng`), and one model key.
Leave `PAYSTACK_SECRET_KEY` empty for now.

**Back up `.env` somewhere safe and off the server.** `CREDENTIAL_ENCRYPTION_KEY` protects stored
connector credentials and provider keys; if it is lost they cannot be recovered.

## 3. Start it

```bash
./deploy.sh up
```

This builds the API image, starts the datastores, applies the migrations as the database superuser,
sets the API role's password, starts the API and puts Caddy in front. It waits for
`/api/v1/health/ready` and prints the result:

```
configured: model=yes  paystack=no (waiting for the key)  stripe=no  email=no
```

Check it from your laptop: `curl https://api.breno.ng/api/v1/health/ready` should report Postgres,
Neo4j and Redis as `up`. The first request can take a few seconds while Caddy gets the certificate;
if it never does, the DNS record or port 80 is the cause.

## 4. Point the web app and the landing site at it

From any machine where the Vercel CLI is signed in (the repository root is fine):

```bash
VERCEL_ORG_ID=team_SQlJm6eGpQh3H71bJtNUTnyi \
VERCEL_PROJECT_ID_WEB=prj_29xLwGzC699fn1N4BHmeIH6i3XX9 \
VERCEL_PROJECT_ID_LANDING=prj_F5k9smeEm0No6TpziHw4GUa4wxT1 \
  infra/deploy/vercel-env.sh https://api.breno.ng
```

It sets `NEXT_PUBLIC_API_URL`, the site and app origins and `COOKIE_DOMAIN=.breno.ng` on both projects
and redeploys them (these values are baked in at build time). Afterwards, sign-up and sign-in work on
`app.breno.ng`, the wallet shows the 100 starter coins, and the billing page lists the naira packs.

## 5. Turn on payments when the Paystack key arrives

1. In the Paystack dashboard, copy the **secret key** (start with the test key, `sk_test_...`).
2. In the dashboard under Settings, API keys and webhooks, add a webhook:
   `https://api.breno.ng/api/v1/billing/webhooks/paystack`
3. On the server: put the key in `.env` as `PAYSTACK_SECRET_KEY=...`, then `./deploy.sh up`.
4. Buy the smallest pack on the billing page with a Paystack test card. You return to
   `/billing?checkout=paystack&reference=...`; the page confirms the payment with Paystack and the
   coins appear. The webhook credits it too, once: the two paths share one idempotency key.
5. Going live is the same steps with the live key.

The VAT line (7.5%) is added by the API on the naira rail. The amount charged must equal the pack's
price plus VAT or the payment is refused, so the public prices and the charge cannot drift apart.

Dollar packs need Stripe (`STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET`). Until then the billing
page shows naira packs only, and the public pricing page shows only naira too. When Stripe is ready,
set `NEXT_PUBLIC_USD_PACKS=1` on the landing project and redeploy it.

## Everyday operation

| Task | Command |
|---|---|
| Add an admin-portal administrator | `./deploy.sh admin-create you@breno.ng "Name" operator` ([admin-portal.md](admin-portal.md)) |
| Status and what is configured | `./deploy.sh status` |
| Logs | `./deploy.sh logs api` (or `postgres`, `neo4j`, `caddy`) |
| Update to the latest `main` | `./deploy.sh update` (migrations run before the new API starts) |
| Database shell | `./deploy.sh psql` |
| Backup | `./deploy.sh backup` (Postgres, Nango, Neo4j and `.env`, encrypted, copied off-site) |
| Prove a backup restores | `./deploy.sh backup-verify` |
| Stop | `./deploy.sh down` (data stays; deleting volumes is refused) |

**Schedule the backup** (daily, encrypted, copied off the server) and prove it restores: set the
`BACKUP_*` lines in `.env` and follow section 9 of [deploy-contabo.md](deploy-contabo.md). A server
specific walkthrough for Contabo, with DNS, hardening and Nango, is in the same file.

Neo4j, Redis and the bundled MinIO (if used) live in Docker volumes. The nightly backup covers Postgres, Nango and Neo4j; with `S3_ENDPOINT` set, uploads are in your bucket instead of MinIO. A provider disk snapshot is a useful extra. Postgres holds the coin ledger. See [restore.md](restore.md) for the recovery procedure, and
[key-rotation.md](key-rotation.md) for rotating `CREDENTIAL_ENCRYPTION_KEY`.

## When something does not start

- `./deploy.sh up` prints the last log lines of `api`, `migrate` and `dbroles` if the API never becomes healthy.
- **"refusing to start with APP_ENV=production: ..."** names exactly which safety rule failed
  (a placeholder secret, RLS not engaged, a cleartext connection). The generated `.env` satisfies all of them.
- **No model key**: the API will not start; set one in `.env`.
- **Caddy cannot get a certificate**: the A record is wrong or port 80 is closed.

## What is not here yet

- **Integrations (Nango)** are in the stack but off by default (`NANGO_ENABLED=false`). Turn them on, and register
  the developer apps, with [go-live-checklist.md](go-live-checklist.md) steps 6 and 7. Until then the API reports
  integrations as "not configured"; nothing else is affected.
- **Email.** Without `RESEND_API_KEY` the API sends no mail (verification, invitations).
- **Monitoring and a second host.** One host is one failure domain. The Kubernetes manifests in
  `infra/k8s` are the path to more.

## What was verified

The whole stack was built and started from scratch with this compose file in a fresh Docker
project (nothing reused from a development stack), then exercised over HTTPS through Caddy with its
local certificate:

- every container healthy, `/health/ready` reporting Postgres, Neo4j and Redis up;
- a new account created, with 100 starter coins in its wallet;
- the billing page's pack list returning the four naira packs;
- Paystack webhooks: a forged signature, a short payment and a wrong currency are all refused with no
  coins credited; a correct payment credits exactly the pack's coins; replaying it credits nothing more;
- a `pg_dump` backup containing the schema, including the coin ledger.

Not verified here, because it needs real credentials: a live call to Paystack (checkout
initialisation), a real model answer, outbound email, and a real certificate from Let's Encrypt.
