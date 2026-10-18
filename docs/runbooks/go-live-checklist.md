# Go-live checklist: what only you can do

Everything in the repository is built and was exercised end to end on a test stack. What is left is the
parts that need **your accounts, your domain and your credentials**. This is the list, in order, with where
to click. Detail for the commands is in [deploy-backend.md](deploy-backend.md).

Time in brackets is a realistic estimate of hands-on time, not waiting time.

## What "connected" means

| | Apps | What Breno does with them |
|---|---|---|
| **Bring knowledge in** (sync into your memory) | **7**: Slack, Google Drive, Gmail, Notion, GitHub, Jira, Linear | Reads their content on a schedule and keeps it, with a link back to the original |
| **Connect only** | the other ~1,030 in the catalog | You can sign in to them through Nango, and they can be used for actions and MCP sign-in. **Nothing is ingested from them.** |

**Right now none of the 7 is connected**, because Nango is not hosted yet and no developer app exists for any of
them. After steps 6 and 7 below, each of the 7 works as soon as you register its developer app. The other apps
additionally need their own provider entry added in Nango's dashboard; that is not part of this checklist and
is not needed for launch.

## 1. Server and DNS [30 min]

1. **AWS**: launch an EC2 instance, Ubuntu 24.04, **t3.large (2 vCPU, 8 GB RAM)**, 60 GB disk. (8 GB because
   Nango adds about 1.5 GB on top of the API, Postgres and Neo4j. Without Nango, a 4 GB `t3.medium` is enough.)
2. Allocate an **Elastic IP** and attach it, so the address survives a reboot.
3. **Security group**: allow inbound **22** from your own IP only, and **80** and **443** from anywhere. Nothing else.
4. **DNS** for `breno.ng` at your registrar: three **A records** pointing at the Elastic IP:
   `api`, `nango`, `connect` (that is `api.breno.ng`, `nango.breno.ng`, `connect.breno.ng`).

## 2. Start the backend [30 min]

On the server:

```bash
sudo apt-get update && sudo apt-get install -y ca-certificates curl git openssl
curl -fsSL https://get.docker.com | sudo sh && sudo usermod -aG docker "$USER"   # then log out and in
git clone https://github.com/Brainers-Labs/Brainers.git breno && cd breno/infra/deploy
./deploy.sh init
nano .env        # set the three lines below, nothing else yet
```

In `.env` set `API_DOMAIN=api.breno.ng`, `FRONTEND_URL=https://app.breno.ng`, and **one model key**
(`GEMINI_API_KEY=...` from aistudio.google.com is the quickest). Then:

```bash
./deploy.sh up
curl https://api.breno.ng/api/v1/health/ready     # Postgres, Neo4j and Redis "up"
```

**Copy `.env` somewhere safe off the server** (a password manager). If `CREDENTIAL_ENCRYPTION_KEY` or
`NANGO_ENCRYPTION_KEY` is lost, what they protect cannot be recovered.

## 3. Point the web app and landing site at it [10 min]

On your Mac, with the Vercel CLI signed in:

```bash
VERCEL_ORG_ID=team_SQlJm6eGpQh3H71bJtNUTnyi \
VERCEL_PROJECT_ID_WEB=prj_29xLwGzC699fn1N4BHmeIH6i3XX9 \
VERCEL_PROJECT_ID_LANDING=prj_F5k9smeEm0No6TpziHw4GUa4wxT1 \
  infra/deploy/vercel-env.sh https://api.breno.ng
```

Then open `app.breno.ng`, create an account, and confirm the wallet shows **100 coins**.
(Or tell me and I run it.)

## 4. Email with Resend [20 min]

1. resend.com, **Domains**, add `breno.ng`. Resend shows DNS records (SPF and DKIM): add them at your registrar and wait for "Verified".
2. **API Keys**, create one with "Sending access".
3. Server `.env`: `RESEND_API_KEY=re_...` and `EMAIL_FROM="Breno <contact@breno.ng>"`, then `./deploy.sh up`.
4. Landing contact form (separate, on Vercel): in the `breno-landing` project add `RESEND_API_KEY` and
   `CONTACT_FROM`, and redeploy it.

## 5. Payments with Paystack [20 min, plus Paystack's own verification for live keys]

1. paystack.com, create the business account. Use **test mode** first.
2. **Settings, API Keys & Webhooks**: copy the **test secret key** (`sk_test_...`).
3. In the same page, set the **Webhook URL** to `https://api.breno.ng/api/v1/billing/webhooks/paystack`.
4. Server `.env`: `PAYSTACK_SECRET_KEY=sk_test_...`, then `./deploy.sh up`.
5. On `app.breno.ng/billing` buy the smallest pack with a Paystack test card. You come back to the app and the
   coins appear. Check `./deploy.sh status` shows `paystack=yes`.
6. When Paystack approves your business, repeat 2 to 4 with the **live** key.

## 6. Turn on Nango [20 min]

1. Server `.env`: `NANGO_ENABLED=true` (the domains and secrets are already filled by `init`). Run `./deploy.sh up`.
2. Open `https://nango.breno.ng`. Sign in with the username and password from `.env`
   (`NANGO_DASHBOARD_USERNAME`, `NANGO_DASHBOARD_PASSWORD`).
3. Go to the **prod** environment, **Environment Settings**, and copy the **Secret Key**.
4. Server `.env`: `NANGO_SECRET_KEY=<that key>`. In Nango's dashboard, set the webhook URL to
   `https://api.breno.ng/api/v1/integrations/nango/webhook` and the webhook secret to the value of
   `NANGO_WEBHOOK_SECRET` in `.env`.
5. `./deploy.sh up`. `./deploy.sh status` should now say `nango: on (API linked)`.

## 7. Create the developer apps [15 to 30 min each; do the easy ones first]

For **every** app below, the redirect (callback) URL is `https://nango.breno.ng/oauth/callback`.
Put the credentials in the server `.env` (names in `.env.example`), then run `./deploy.sh nango-setup`.
It is safe to run again whenever you add one; apps you have not filled in are skipped.

| App | Where | What to set |
|---|---|---|
| **Notion** | notion.so/my-integrations, New integration, type **Public** | Redirect URI above; capabilities: read content. Notion asks for your company name, website, privacy and terms URLs. Copy OAuth client ID and secret. |
| **Linear** | linear.app, Settings, API, OAuth applications | Callback URL above. Copy client ID and secret. |
| **Slack** | api.slack.com/apps, Create New App from scratch | OAuth & Permissions: redirect URL above; **Bot Token Scopes**: `chat:write`, `channels:read`, `channels:history`, `files:read`, `users:read`. Basic Information: copy client ID and secret. To install in other workspaces, turn on public distribution. |
| **GitHub** | github.com/settings/apps, New GitHub App | Callback URL above; tick "Request user authorization during installation"; untick Webhook "Active". Repository permissions: Contents (read), Issues (read and write), Pull requests (read), Metadata (read). **Generate a private key** and save it on the server as `infra/deploy/secrets/github-app.pem`. Copy App ID, client ID, client secret and the app's public link. |
| **Jira** | developer.atlassian.com/console, Create, OAuth 2.0 integration | Callback URL above; Permissions: add **Jira API** with scopes `read:jira-work`, `write:jira-work`, `read:jira-user`. Copy client ID and secret (`ATLASSIAN_*`). |
| **Google Drive and Gmail** | console.cloud.google.com, new project | Enable the **Drive**, **Gmail** and **Calendar** APIs. **OAuth consent screen**: External, add yourself as a test user. **Credentials**, Create OAuth client ID, Web application, redirect URI above. One client serves all three (`GOOGLE_*`). |

**Google is the slow one.** Until Google verifies the app, only the test users you list (up to 100) can connect.
Drive read needs a verification review; **Gmail read** is a "restricted" scope that also needs a paid security
assessment, so it is off by default (`GOOGLE_MAIL_READ` stays empty). Start the Google verification early, and launch
with Notion, Linear, Slack, GitHub and Jira meanwhile.

**Check each one:** in the app, open **Sources**, connect the app, and run a sync; the items appear in Knowledge
with a link back to the original.

## 8. The admin portal [30 min]

1. On the server: `./deploy.sh admin-create you@breno.ng "Your Name" operator`. Note the one-time password it prints.
2. On your Mac: `npx vercel@64.0.2 project add breno-admin`; in the Vercel dashboard set its **Root Directory** to
   `apps/admin`, add the environment variable `ADMIN_API_URL=https://api.breno.ng`, the domain `admin.breno.ng`
   (add the DNS record Vercel shows), and turn on **Deployment Protection**.
3. Add the GitHub secret `VERCEL_PROJECT_ID_ADMIN` (from `vercel project inspect breno-admin`), then run the
   `Deploy to Vercel` workflow with app = admin and production ticked. (Or tell me and I deploy it.)
4. Open `https://admin.breno.ng`, sign in, change the password, scan the QR code, save the recovery codes.

Full detail: [admin-portal.md](admin-portal.md).

## 9. Before you call it live [30 min]

- **Backups**: set the `BACKUP_*` lines in `.env`, schedule `./deploy.sh backup`, and run `./deploy.sh backup-verify` once (section 9 of deploy-contabo.md).
- **Uptime**: add a free external monitor (UptimeRobot or similar) on `https://api.breno.ng/api/v1/health/ready`
  with email alerts to you. The API cannot report its own outage.
- **GitHub**: Settings, Environments, `production`: add yourself as a required reviewer, so a push cannot deploy
  silently. Once Actions billing is fixed, make `Company Brain CI` a required check on `main`.
- **Paystack live key** swapped in (step 5.6) and one real small purchase made and refunded.

## Done when

- [ ] `https://api.breno.ng/api/v1/health/ready` is healthy
- [ ] You can sign up on `app.breno.ng`, get 100 coins, and verify your email arrives
- [ ] A Paystack test purchase credits coins, and a replayed webhook does not credit twice
- [ ] Nango shows `API linked`, and at least Notion, Linear, Slack and GitHub connect and sync
- [ ] A backup exists off the server and an uptime alert reaches you
