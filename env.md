# Breno environment variables: what each means and how to get it

Covers every variable in the six `.env.example` files. No real values appear here.

| File | Used for | Copy to |
|---|---|---|
| `.env.example` (root) | Local development of the Go API (and compose stack) | `.env` |
| `infra/deploy/.env.example` | Production on one Docker host | `infra/deploy/.env` (`deploy.sh init` does this and generates the secrets) |
| `infra/docker/nango/.env.example` | Local self-hosted Nango (integrations) | `infra/docker/nango/.env` |
| `apps/web/.env.example` | Web app (Next.js) | `apps/web/.env.local` |
| `apps/admin/.env.example` | Admin portal (Next.js) | `apps/admin/.env.local` |
| `apps/landing/.env.example` | Marketing site (Next.js) | `apps/landing/.env.local` |

> **Security warning.** The root `.env.example` currently holds values that look real, not placeholders: the Gemini key, the Cloudflare R2 access key and secret, the R2 endpoint, `JWT_SECRET`, both `CREDENTIAL_ENCRYPTION_KEY*` values and the Resend key. The file is tracked by git and `AGENTS.md` says never to commit secrets. If any were ever committed or pushed, treat them as leaked: rotate each one at its provider, then put placeholders back in the example. For the encryption key, follow `docs/runbooks/key-rotation.md`.

---

## Quick conventions

- **Generate a random secret:** `openssl rand -base64 48` (or `-hex 32` for hex). On Windows without openssl, use Git Bash, which includes it.
- **Required** means the API refuses to boot in production without it. **Optional** means the feature switches itself off.
- A line starting with `#` is commented out, so the default or "off" behaviour applies.

---

# Part 1: Root `.env.example` (API, local development)

## 1. Global / server (required)

| Variable | What it does | How to get it |
|---|---|---|
| `APP_ENV` | Runtime mode: `development`, `staging` or `production`. Production turns on strict checks (TLS database, TLS Neo4j, no placeholder secrets). | Choose it. Use `development` locally. |
| `APP_PORT` | Port the Go API listens on. | Choose it. Default `8080`. If your other project holds 8080, use another port and update `API_BASE_URL` and the frontends' API URLs to match. |
| `APP_DEBUG` | Verbose logs and tracing. | `true` locally, `false` in production. |
| `STORAGE_PATH` | Local disk folder for uploaded and captured files. Used only when `STORAGE_DRIVER` is not `s3`. | Any writable path, e.g. `./storage`. |
| `FRONTEND_URL` | Public URL of the web app. Used to build links in emails (invitations, shared quiz links, verification) and the Google/GitHub login redirects. | Your app origin: `http://localhost:3000` locally, `https://app.breno.ng` in production. |

## 2. LLM provider (required: pick one)

Priority if several are set: Gemini, then Qwen, then GLM. The same key also drives embeddings and the trust/grounding audit.

### Option A: Google Gemini (default)

| Variable | What it does |
|---|---|
| `GEMINI_API_KEY` | API key for Gemini chat, embeddings, image reading and (by default) transcription. |
| `GEMINI_API_BASE` | OpenAI-compatible endpoint. Default `https://generativelanguage.googleapis.com/v1beta/openai`. Rarely changed. |
| `GEMINI_MODEL_NAME` | Chat model. Default `gemini-flash-latest`. `gemini-flash-lite-latest` is a cheaper fallback when you hit the daily free-tier quota. |

**Get the key:**
1. Go to https://aistudio.google.com/apikey and sign in with a Google account.
2. Click **Create API key**, choose or create a Google Cloud project.
3. Copy the key into `GEMINI_API_KEY`.
4. For production traffic, enable billing on that Cloud project. The free tier has per-model daily quotas.

### Option B: Alibaba Qwen / DashScope

| Variable | What it does |
|---|---|
| `QWEN_API_KEY` | DashScope API key. |
| `QWEN_API_BASE` | Endpoint, e.g. `https://dashscope-intl.aliyuncs.com/compatible-mode/v1`. |
| `QWEN_MODEL_NAME` | Model, e.g. `qwen-plus`. |

**Get the key:** create an Alibaba Cloud account, open **Model Studio** (DashScope) at https://modelstudio.console.alibabacloud.com, go to **API Key**, create one, and copy it.

### Option C: Zhipu GLM (legacy fallback)

| Variable | What it does |
|---|---|
| `GLM_API_KEY` | Zhipu key. |
| `GLM_API_BASE` | Default `https://open.bigmodel.cn/api/paas/v4`. |
| `GLM_MODEL_NAME` | Default `glm-4`. |

**Get the key:** register at https://open.bigmodel.cn, open **API Keys**, create a key.

### Other model settings

| Variable | What it does | How to get it |
|---|---|---|
| `EMBEDDING_MODEL_NAME` | Overrides the embedding model. By default it reuses the chat provider's key and picks `gemini-embedding-001` (Gemini) or `text-embedding-v3` (others). | Leave empty unless you need another model; pick the name from your provider's model list. |
| `ANTHROPIC_API_KEY` | Optional Claude key. Used as a generation fallback and as the judge that re-checks every answer against its cited evidence. | https://console.anthropic.com, **Settings > API Keys > Create Key**. Add billing credit first. |
| `ANTHROPIC_MODEL` | Which Claude model to use. | Use a model ID from the Anthropic docs (the example uses `claude-sonnet-5`). |

### Audio transcription (optional)

| Variable | What it does | How to get it |
|---|---|---|
| `TRANSCRIBE_PROVIDER` | `openai`, `dashscope` or `gemini`. Speech-to-text for meetings, mic recordings and media. | Choose one. `gemini` needs nothing extra if `GEMINI_API_KEY` is set. |
| `OPENAI_API_KEY` | Required when the provider is `openai` (Whisper). | https://platform.openai.com/api-keys, **Create new secret key**. Add billing. |
| `TRANSCRIBE_MODEL_NAME` | Model name, e.g. `whisper-1`. | Choose it. |
| `TRANSCRIBE_API_BASE` | Transcription endpoint, e.g. `https://api.openai.com/v1/audio/transcriptions`. | Provider docs. |

## 2b. File storage (optional; local disk by default)

Set `STORAGE_DRIVER=s3` to use any S3-compatible store. This is needed in production if the host's disk is ephemeral.

| Variable | What it does |
|---|---|
| `STORAGE_DRIVER` | `s3` for object storage; leave unset for local disk (`STORAGE_PATH`). |
| `S3_ENDPOINT` | Store's S3 API URL. |
| `S3_BUCKET` | Bucket name. |
| `S3_REGION` | Region. `auto` for Cloudflare R2. |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | Credentials for the bucket. |

**Get them (Cloudflare R2):**
1. Cloudflare dashboard, then **R2 Object Storage > Create bucket** (e.g. `breno`).
2. On the R2 overview page, copy the **S3 API** endpoint `https://<account-id>.r2.cloudflarestorage.com` into `S3_ENDPOINT`.
3. **Manage R2 API Tokens > Create API token**, permission **Object Read & Write**, scoped to the bucket.
4. Copy the **Access Key ID** and **Secret Access Key** (the secret is shown once).
5. For AWS S3 instead: create a bucket, create an IAM user with access to just that bucket, and use its access key pair, with your region.

## 3. PostgreSQL (required)

Must have the pgvector extension (the app runs `CREATE EXTENSION vector`).

| Variable | What it does | How to get it |
|---|---|---|
| `DB_HOST`, `DB_PORT` | Where Postgres runs. | `localhost:5432` for local Docker. Production uses the compose service. |
| `DB_USER`, `DB_PASSWORD` | Login. | Local: whatever your container uses (`postgres`/`postgres`). Production: a strong generated password. |
| `DB_NAME` | Database name. | Choose it (`company_brain_dev` locally). |
| `DB_SSLMODE` | TLS mode. `disable` is allowed only in development; production needs `require` or `verify-full`. | Set by environment. |
| `DB_RLS_ENFORCE` | Turns on row-level security policies. | `true` to enforce, `false` otherwise. |

## 4. Neo4j (required)

| Variable | What it does | How to get it |
|---|---|---|
| `NEO4J_URI` | Knowledge graph connection. Production must use `bolt+s://` or `neo4j+s://`. | Local: `bolt://localhost:7687`. Hosted: Neo4j AuraDB connection string. |
| `NEO4J_USER` | Login, normally `neo4j`. | Default. |
| `NEO4J_PASSWORD` | Password. `change-me` and empty are refused in production. APOC must be installed. | Generate one: `openssl rand -base64 24`. |

## 5. Redis (required)

| Variable | What it does | How to get it |
|---|---|---|
| `REDIS_HOST`, `REDIS_PORT` | Cache / key-value server. | `localhost:6379` locally. |
| `REDIS_PASSWORD` | Redis password. Empty for local Docker. | Generate one in production. |
| `REDIS_DB` | Redis database number. | `0`. |

## 6. Security (required)

| Variable | What it does | How to get it |
|---|---|---|
| `JWT_SECRET` | Signs login tokens. Changing it logs everyone out. | `openssl rand -base64 48` |
| `CREDENTIAL_ENCRYPTION_KEY` | Encrypts stored connector credentials (OAuth tokens, API keys) at rest. Different from `JWT_SECRET`. If lost, every integration must be re-authorized. Refused in production if empty or a placeholder. | `openssl rand -base64 48`. Keep an offline backup. |
| `CREDENTIAL_ENCRYPTION_KEYS` | Key rotation list, `version:key,version:key`, newest first. Overrides the single key when set. Adding a key does not re-encrypt data; run `company-brain-reseal` (see `docs/runbooks/key-rotation.md`), then drop the old key. | Generate the new key as above, put it first with a higher version number. |

## 6b. Login and email (optional)

| Variable | What it does | How to get it |
|---|---|---|
| `RESEND_API_KEY` | Sends verification, welcome, password-reset and invitation emails. Without it, emails are only logged by the API. | 1. Sign up at https://resend.com. 2. **Domains > Add Domain**, add the DNS records, wait for verified. 3. **API Keys > Create API Key** (sending access). |
| `EMAIL_FROM` | Sender shown on emails, e.g. `Breno <info@breno.ng>`. Must be on a domain verified in Resend. | Choose an address on your verified domain. |
| `GOOGLE_CLIENT_ID` | Enables "Continue with Google" (public client ID only, no secret). | 1. https://console.cloud.google.com, create or pick a project. 2. **APIs & Services > OAuth consent screen**, configure it. 3. **Credentials > Create credentials > OAuth client ID > Web application**. 4. Add authorized redirect URI `{FRONTEND_URL}/google/callback`. 5. Copy the Client ID. |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | Enables "Continue with GitHub". | 1. GitHub **Settings > Developer settings > OAuth Apps > New OAuth App**. 2. Callback URL `{FRONTEND_URL}/github/callback`. 3. Copy the Client ID, then **Generate a new client secret** and copy it. |

## 7. Enterprise SSO (optional)

| Variable | What it does | How to get it |
|---|---|---|
| `OIDC_ISSUER` | Issuer URL of a customer's own identity provider (Okta, Keycloak, Entra, etc.). Enables `POST /api/v1/auth/oidc/login`. Never auto-creates accounts. | From the IdP's OIDC discovery page (the URL before `/.well-known/openid-configuration`). |
| `OIDC_CLIENT_ID` | The audience the ID token must target. | Register Breno as an OIDC application in that IdP and copy its client ID. |

## 8. Webhook signature secrets (optional, per connector)

`WEBHOOK_SECRET_SLACK`, `_GITHUB`, `_GITLAB`, `_LINEAR`, `_JIRA`, `_NOTION`, `_CONFLUENCE`, `_GOOGLE_DRIVE`, `_ONEDRIVE`.

Incoming webhooks are HMAC-verified against these. In development an unsigned webhook is accepted with a warning; elsewhere it is rejected. Set only the ones for connectors you use.

**Get each:** you choose the secret (`openssl rand -hex 32`) and enter the same value in two places: the variable, and the signing-secret/secret field when you create the webhook in that provider's settings (GitHub: repo/org **Settings > Webhooks > Secret**; GitLab: **Webhooks > Secret token**; Slack uses the app's **Signing Secret** from **Basic Information**; others in their webhook settings). Point each webhook at the API's webhook URL for that connector.

## 8b. Connector OAuth apps (optional)

Only Microsoft and Salesforce are here. GitHub and Slack connect through Nango (Part 3), so the old `CONNECTOR_GITHUB_*` and `CONNECTOR_SLACK_*` variables were removed.

| Variable | What it does | How to get it |
|---|---|---|
| `API_BASE_URL` | This API's own public origin. Baked into every OAuth `redirect_uri`. In production it must be the real hostname, not localhost. | `http://localhost:8080` locally; `https://api.breno.ng` in production. |
| `CONNECTOR_MICROSOFT_CLIENT_ID` / `_SECRET` | One Entra app for Teams, OneDrive, Outlook and SharePoint. | Azure portal > **Microsoft Entra ID > App registrations > New registration**. Redirect URI (Web) `{API_BASE_URL}/api/v1/connectors/oauth/microsoft/callback`. Copy the **Application (client) ID**. **Certificates & secrets > New client secret**, copy the **Value**. |
| `CONNECTOR_MICROSOFT_TENANT_ID` | Which tenants may sign in. `common` allows any work, school or personal account. | Leave `common`, or paste your Directory (tenant) ID from the app's Overview page. |
| `CONNECTOR_SALESFORCE_CLIENT_ID` / `_SECRET` | Powers "Connect with Salesforce". | Salesforce **Setup > App Manager > New Connected App**, enable OAuth, callback `{API_BASE_URL}/api/v1/connectors/oauth/salesforce/callback`. Consumer Key is the ID, Consumer Secret is the secret. |
| `CONNECTOR_SALESFORCE_LOGIN_URL` | Login host. `https://login.salesforce.com`, or `https://test.salesforce.com` for a sandbox, or a My Domain URL. | Pick by org type. |

Gmail is deliberately excluded: Google requires a restricted-scope security review (see `docs/operations/API_CREDENTIALS.md`).

## 8c. Sync request budgets (optional; needs Redis)

| Variable | What it does |
|---|---|
| `SYNC_REQUEST_BUDGET` | `true` (default) makes sync jobs book a token against each provider's rate limit and defer instead of failing. |
| `SYNC_BUDGET_GLOBAL_FANOUT` | Deployment-wide ceiling = this number × one workspace's allowance. `0` means no ceiling. Default 8. |
| `SYNC_BUDGET_LIMITS` | Per-provider per-minute override, e.g. `github=83,linear=83`. Use only if you know your own API tier. |

Nothing to obtain; these are tuning knobs. See `docs/operations/SYNC_REQUEST_BUDGETS.md`.

## 9. Monitoring (optional)

| Variable | What it does | How to get it |
|---|---|---|
| `AI_CHUNK_CONCURRENCY` | How many sections of one document are analysed at once (1 to 16, default 4). Higher finishes long documents sooner but reaches the model provider's rate limit sooner. | Leave the default unless documents are slow and the provider has headroom. |
| `LOG_LEVEL` | `debug`, `info`, `warn` or `error`. | Choose it. |
| `LOG_FORMAT` | `json` for production, `console` for readable local logs. | Choose it. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Sends OpenTelemetry traces. No-op if unset. Give the bare origin; `/v1/traces` is appended. | Your collector (`https://otel-collector:4318`) or a vendor's OTLP/HTTP URL (Honeycomb, Grafana Cloud, Datadog). |
| `OTEL_EXPORTER_OTLP_HEADERS` | Auth header for SaaS collectors, e.g. `x-honeycomb-team=<key>`. Standard OTel variable. | From the vendor's dashboard (API key / ingest key). |
| `NEXT_PUBLIC_SENTRY_DSN` | Frontend error tracking DSN, inlined at build time. | https://sentry.io, create a project (Next.js), **Settings > Client Keys (DSN)**. |
| `SENTRY_DSN` | Server-side Next.js DSN. Falls back to the public one. | Same DSN. |

Prometheus metrics at `/api/v1/metrics` need no variable.

## Integrations: self-hosted Nango (optional)

| Variable | What it does | How to get it |
|---|---|---|
| `NANGO_SERVER_URL` | Where the API reaches Nango. | `http://localhost:3013` after starting `infra/docker/nango/docker-compose.yml`. |
| `NANGO_SECRET_KEY` | Lets the API call Nango. Unset means `/integrations` reports "not configured". | Open the Nango dashboard, **Environment Settings**, copy the dev environment **Secret key**. |
| `NANGO_PUBLIC_SERVER_URL` | Nango as browsers reach it (the Connect UI). Defaults to `NANGO_SERVER_URL`. | Set it only when the public address differs. |
| `NANGO_WEBHOOK_SECRET` | Key used to verify Nango's auth webhooks. Normally the secret key is enough. | Only if you want a different key; otherwise leave unset. |
| `MCP_ALLOW_PRIVATE_NETWORKS` | Dev only: lets the MCP gateway call http and private/local addresses. Ignored in production. | `true` for local MCP testing. |

## Mobile push (optional)

Leave unset and push stays off.

| Variable | What it does | How to get it |
|---|---|---|
| `APNS_KEY_ID` | 10-character key ID of the Apple push key. | Apple Developer > **Certificates, Identifiers & Profiles > Keys > +**, enable **Apple Push Notifications service (APNs)**, download the `.p8` (only once). The Key ID is shown. |
| `APNS_TEAM_ID` | Your 10-character team ID. | Apple Developer > **Membership details**. |
| `APNS_BUNDLE_ID` | iOS app bundle ID (`ai.breno.app`). | Matches `apps/ios`. |
| `APNS_PRIVATE_KEY_PATH` | Path to the `AuthKey_<KeyID>.p8` file. | Where you saved the download. |
| `APNS_ENVIRONMENT` | `sandbox` for dev builds, `production` for App Store/TestFlight. | Choose it. |
| `FCM_PROJECT_ID` | Firebase project ID. | Firebase console > **Project settings > General**. |
| `FCM_SERVICE_ACCOUNT_JSON_PATH` | Path to the service-account JSON. | Firebase console > **Project settings > Service accounts > Generate new private key**. Also put `google-services.json` in `apps/android/app/` (not a server secret). |

Apple requires a paid Apple Developer Program membership.

## Coin wallet billing (optional)

Without a rail's keys, that currency's checkout is unavailable; everything else works.

| Variable | What it does | How to get it |
|---|---|---|
| `STRIPE_SECRET_KEY` | USD payments. | Stripe dashboard > **Developers > API keys**, use `sk_test_...` until live. |
| `STRIPE_WEBHOOK_SECRET` | Verifies Stripe webhooks. | **Developers > Webhooks > Add endpoint** `<api>/api/v1/billing/webhooks/stripe`, event `checkout.session.completed`; copy the **Signing secret** (`whsec_...`). |
| `BILLING_SUCCESS_URL` / `BILLING_CANCEL_URL` | Where Stripe returns the user. Default to localhost placeholders. | Your web app's billing page, e.g. `https://app.breno.ng/billing?checkout=success`. |
| `PAYSTACK_SECRET_KEY` | Naira payments. This one key both calls the API and verifies webhooks. | Paystack dashboard > **Settings > API Keys & Webhooks**. Use `sk_test_...` until live. Add webhook `<api>/api/v1/billing/webhooks/paystack` for `charge.success`. |
| `PAYSTACK_CALLBACK_URL` | Where Paystack returns the user after paying. | Billing page URL, e.g. `https://app.breno.ng/billing?checkout=paystack`. |

## 10. Frontend

| Variable | What it does | How to get it |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | Origin of the Go API. Read only inside the web app's server routes. In compose it is set automatically to the backend service. | `http://localhost:8080` locally; the backend's URL elsewhere. |

## 11. Ask Breno, admin portal and optional inputs

| Variable | What it does | How to get it |
|---|---|---|
| `ASK_BRENO_MODEL` | Gemini model for the Ask Breno chat. Empty means the platform model. Needs `GEMINI_API_KEY`. | A Gemini model name, e.g. `gemini-3.1-flash-lite`. |
| `ASK_BRENO_DAILY_CAP` | Max Ask Breno answers per day, so the public endpoint can't run up the bill. | Choose a number (2000 in the example). |
| `GEMINI_MODEL` | Model for everything else on Gemini. Empty means the provider default. | Gemini model name. |
| `PLATFORM_DB_USER` | Read-only database role for the admin portal (created by migration 102). | `brainers_platform`. |
| `PLATFORM_DB_PASSWORD` | Its password. Without it the admin portal is off. | `openssl rand -base64 24`. |
| `MIGRATE_ON_START` | Run DB migrations at API startup. Production compose turns it off and runs them as a step. | `true` locally. |
| `MCP_ALLOWED_ORIGINS` | Comma-separated browser origins allowed to call the MCP endpoint. | List your trusted origins. |
| `MCP_SESSION_SECRET` | Signs MCP sessions. | `openssl rand -base64 48`. |
| `TAVILY_API_KEY` | Web search for "ask the web" answers. | https://tavily.com, sign up, copy the key from the dashboard. |
| `ZOOM_ACCOUNT_ID`, `ZOOM_CLIENT_ID`, `ZOOM_CLIENT_SECRET`, `ZOOM_WEBHOOK_SECRET` | Pull Zoom meeting recordings. | https://marketplace.zoom.us > **Develop > Build App > Server-to-Server OAuth**. The three IDs/secret are on **App Credentials**. Add recording scopes. Under **Feature**, add an event subscription; its **Secret Token** is `ZOOM_WEBHOOK_SECRET`. |
| `WHATSAPP_VERIFY_TOKEN` | Token Meta checks when you register the webhook. | You invent it (`openssl rand -hex 16`) and enter the same value in Meta's webhook setup. |
| `WHATSAPP_ACCESS_TOKEN` | Calls the WhatsApp Cloud API. | https://developers.facebook.com > create a Business app > **WhatsApp > API Setup**; for production create a permanent **System User** token in Business Settings. |
| `WHATSAPP_PHONE_NUMBER_ID` | ID of the sending number. | Shown on **WhatsApp > API Setup**. |
| `WHATSAPP_APP_SECRET` | Verifies Meta's webhook signatures. | Meta app **Settings > Basic > App Secret**. |
| `WHATSAPP_DISPLAY_NUMBER` | Human-readable number shown to users. | Your WhatsApp business number, e.g. `+234...`. |

---

# Part 2: `infra/deploy/.env.example` (production, one Docker host)

Run `deploy.sh init`. It copies the file to `.env` and **generates every secret under "generated"**. You fill the lines marked FILL.

| Variable | What it does | How to get it |
|---|---|---|
| `API_DOMAIN` | Public hostname of the API. Its DNS A record must point at the host. | At your DNS provider, add an A record `api.breno.ng` to the server's IP. |
| `FRONTEND_URL` | Web app URL, used for links and the Paystack return. | `https://app.breno.ng`. |
| `HTTP_PORT` / `HTTPS_PORT` | Host ports for the reverse proxy (80/443). | Leave default. |
| `DB_NAME` | Postgres database name. | `breno`. |
| `POSTGRES_PASSWORD` | Postgres superuser password. | Generated by `deploy.sh init`. |
| `APP_DB_PASSWORD` | Password for the app's own database role. | Generated. |
| `PLATFORM_DB_PASSWORD` | Password for the admin portal's read-only role. | Generated. |
| `NEO4J_PASSWORD` | Neo4j password. | Generated. |
| `REDIS_PASSWORD` | Redis password. | Generated. |
| `S3_ENDPOINT`, `S3_REGION` | Where uploads go. Empty endpoint = the bundled MinIO on the server's disk; set it (R2/S3) to use that store instead, and MinIO does not start. | For R2: `https://<account-id>.r2.cloudflarestorage.com` and `auto`. |
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | Object-storage credentials. Generated for the bundled MinIO; replace them with your R2/S3 token when `S3_ENDPOINT` is set. | R2 > Manage API tokens, Object Read & Write on the uploads bucket. |
| `S3_BUCKET` | Bucket name (use a production bucket, e.g. `breno-prod`). | Create it in R2. |
| `BACKUP_AGE_RECIPIENT` | Public key the nightly backup is encrypted to. Keep the private key off the server. | `age-keygen` on your own computer; use the `age1...` public key. |
| `BACKUP_S3_BUCKET`, `BACKUP_S3_ENDPOINT`, `BACKUP_S3_REGION` | A separate bucket for backups only. | Create `breno-backups` in R2; same endpoint; region `auto`. |
| `BACKUP_S3_ACCESS_KEY_ID`, `BACKUP_S3_SECRET_ACCESS_KEY` | A token scoped to the backups bucket only. | R2 > Manage API tokens, Object Read & Write on `breno-backups`. |
| `BACKUP_PREFIX`, `BACKUP_RETENTION_DAYS`, `BACKUP_LOCAL_DAYS`, `BACKUP_MAX_AGE_HOURS` | Folder, how long to keep off-site (30), locally (3), and how old a backup may be before `backup-verify` complains (30h). | Defaults are fine. |
| `BACKUP_HEALTHCHECK_URL` | Optional ping URL, called on success and on failure. | healthchecks.io: create a check, copy its ping URL. |
| `BACKUP_AGE_IDENTITY_FILE` | Private key file, only for `./deploy.sh backup-verify`. | The `age-keygen` output file. |
| `JWT_SECRET` | Signs login tokens. | Generated. |
| `CREDENTIAL_ENCRYPTION_KEY` | Encrypts stored connector credentials and provider keys. Lose it and those are unreadable. | Generated. **Keep an offline copy.** Rotation: `docs/runbooks/key-rotation.md`. |
| `GEMINI_API_KEY` | **FILL.** Model provider; production refuses to start with none. | See Part 1, section 2. |
| `GEMINI_MODEL` | Optional model override. | Gemini model name. |
| `ASK_BRENO_MODEL`, `ASK_BRENO_DAILY_CAP` | Ask Breno chat model and daily answer cap. | See Part 1, section 11. |
| `QWEN_API_KEY`, `QWEN_API_BASE`, `QWEN_MODEL_NAME` | Alternative provider. | See Part 1, section 2, Option B. |
| `OPENAI_API_KEY`, `OPENAI_MODEL` | OpenAI as a provider. | https://platform.openai.com/api-keys. Model from the OpenAI model list. |
| `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL` | Claude fallback and grounding judge. | See Part 1, section 2. |
| `TRANSCRIBE_*` (comment only) | Override transcription provider/key/base/model. `docker-compose.prod.yml` does not pass them through today, so add them there first. By default transcription follows the model key (Gemini). | See Part 1, audio transcription. |
| `PAYSTACK_SECRET_KEY` | Naira billing. Blank means no packs shown and checkout refuses. Also add the webhook `https://<API_DOMAIN>/api/v1/billing/webhooks/paystack` for `charge.success`. | Paystack dashboard > **Settings > API Keys & Webhooks**. |
| `NANGO_ENABLED` | Master switch for the integrations stack. `false` until domains and developer apps exist. | Set `true` when ready (see `docs/runbooks/deploy-backend.md`). |
| `NANGO_DOMAIN` | Public host for Nango. Providers redirect people back here. | DNS A record `nango.breno.ng` to the host. |
| `NANGO_CONNECT_DOMAIN` | Host for the "Connect" pop-up. | DNS A record `connect.breno.ng` to the host. |
| `NANGO_ENCRYPTION_KEY` | Encrypts Nango's stored credentials. **Can never change once set.** Back it up. | Generated by `deploy.sh init`. |
| `NANGO_ADMIN_KEY` | Nango admin key. | Generated. |
| `NANGO_DB_PASSWORD` | Nango's Postgres password. | Generated. |
| `NANGO_DASHBOARD_USERNAME` | Nango dashboard login (`breno`). | Default. |
| `NANGO_DASHBOARD_PASSWORD` | Nango dashboard password. | Generated. |
| `NANGO_WEBHOOK_SECRET` | Verifies Nango webhooks to the API. | Generated. |
| `NANGO_SECRET_KEY` | **FILL after Nango first starts.** Lets the API call Nango. | Log in to the Nango dashboard at `https://<NANGO_DOMAIN>`, **Environment Settings**, copy the **Secret key**. |
| `GOOGLE_CLIENT_ID` / `_SECRET` | Google developer app for Gmail, Calendar and Drive. | See Part 3 (Google). Redirect URL `https://<NANGO_DOMAIN>/oauth/callback`. |
| `GOOGLE_MAIL_READ` | `true` also requests Gmail read access. Google treats it as restricted and requires a security assessment. | Leave blank unless approved. |
| `SLACK_CLIENT_ID` / `_SECRET` | Slack developer app. | See Part 3. |
| `GITHUB_APP_ID`, `GITHUB_APP_LINK`, `GITHUB_APP_CLIENT_ID`, `GITHUB_APP_CLIENT_SECRET` | GitHub App details. The private key goes in `./secrets/github-app.pem` (git-ignored). | See Part 3. |
| `ATLASSIAN_CLIENT_ID` / `_SECRET` | Jira OAuth app. | See Part 3. |
| `LINEAR_CLIENT_ID` / `_SECRET` | Linear OAuth app. | See Part 3. |
| `NOTION_CLIENT_ID` / `_SECRET` | Notion public integration. | See Part 3. |
| `RESEND_API_KEY`, `EMAIL_FROM` | Transactional email key and verified sender. | See Part 1, section 6b. |
| `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET` | USD packs appear only when both are set. | See Part 1, billing. |
| `SENTRY_DSN` | Error tracking. | Sentry project settings. |
| `LOG_LEVEL` | `debug`, `info`, `warn`, `error`. | Choose it. |
| `TAVILY_API_KEY` | Web search. | https://tavily.com. |
| `ZOOM_*`, `WHATSAPP_*` | Zoom recordings and WhatsApp capture. | See Part 1, section 11. |
| `TAG` | Docker image tag compose builds and runs. `deploy.sh` sets it per release. | Leave to the script. |
| `NANGO_SERVER_URL_INTERNAL` | Only if Nango runs outside this compose file. | e.g. `http://nango-server:3003`. |
| `MCP_ALLOWED_ORIGINS` | Browser origins allowed to call MCP. | Comma-separated list. |
| `PG_SHARED_BUFFERS`, `NEO4J_HEAP`, `NEO4J_PAGECACHE` | Memory sizing. Raise on bigger hosts. | Tune to host RAM (roughly 25% of RAM for Postgres shared buffers). |

---

# Part 3: `infra/docker/nango/.env.example` (local Nango) and developer apps

The same developer-app variables appear in the production file. Local OAuth redirect URL: `http://localhost:3013/oauth/callback`. Production: `https://<NANGO_DOMAIN>/oauth/callback`. Leave an integration blank and it is skipped by `./setup-integrations.sh`.

## Nango secrets (generate with `openssl rand -base64 32`)

| Variable | What it does |
|---|---|
| `NANGO_ENCRYPTION_KEY` | Encrypts stored credentials. **Never change once set.** |
| `NANGO_ADMIN_KEY` | Admin API key. |
| `NANGO_DB_PASSWORD` | Nango's database password. |
| `NANGO_DASHBOARD_USERNAME` | Dashboard login, `breno`. |
| `NANGO_DASHBOARD_PASSWORD` | Dashboard password (generate). |

## Developer apps: step by step

**Google** (`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_MAIL_READ`)
1. https://console.cloud.google.com, create a project.
2. **APIs & Services > Library**: enable Gmail API, Google Calendar API, Google Drive API.
3. **OAuth consent screen**: configure it and add test users.
4. **Credentials > Create credentials > OAuth client ID > Web application**.
5. Add the redirect URL above. Copy the Client ID and Secret.
6. `GOOGLE_MAIL_READ=true` only if you accept Google's restricted-scope assessment.

**Slack** (`SLACK_CLIENT_ID`, `SLACK_CLIENT_SECRET`)
1. https://api.slack.com/apps > **Create New App > From scratch**.
2. **OAuth & Permissions**: add redirect URL, and bot scopes `chat:write` and `channels:read`.
3. **Basic Information > App Credentials**: copy Client ID and Client Secret.

**GitHub App** (`GITHUB_APP_ID`, `GITHUB_APP_LINK`, `GITHUB_APP_CLIENT_ID`, `GITHUB_APP_CLIENT_SECRET`, `GITHUB_APP_PRIVATE_KEY_FILE`)
1. https://github.com/settings/apps > **New GitHub App**.
2. Callback URL: the redirect URL above. Permissions: **Issues: read & write**.
3. After creating, copy the **App ID** and **Client ID**; **Generate a new client secret**.
4. **Generate a private key**: save the `.pem` next to the env file (locally; production uses `./secrets/github-app.pem`) and set `GITHUB_APP_PRIVATE_KEY_FILE` to its name.
5. `GITHUB_APP_LINK` is the public page, e.g. `https://github.com/apps/breno-dev`.

**Atlassian / Jira** (`ATLASSIAN_CLIENT_ID`, `ATLASSIAN_CLIENT_SECRET`)
1. https://developer.atlassian.com/console/myapps > **Create > OAuth 2.0 integration**.
2. **Permissions**: add Jira API scopes `read:jira-work`, `write:jira-work`, `read:jira-user`.
3. **Authorization**: set the callback URL. **Settings**: copy Client ID and Secret.

**Linear** (`LINEAR_CLIENT_ID`, `LINEAR_CLIENT_SECRET`)
Linear > **Settings > API > OAuth applications > Create new**. Add the callback URL and copy the credentials.

**Notion** (`NOTION_CLIENT_ID`, `NOTION_CLIENT_SECRET`)
https://www.notion.so/my-integrations > **New integration**, type **Public**. Add the redirect URI and copy the OAuth client ID and secret.

---

# Part 4: `apps/web/.env.example`

| Variable | What it does | How to get it |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | Origin of the Go API (with or without `/api/v1`). The browser only calls the app's own `/api` routes, which forward here. Default `http://localhost:8080`. | Your API URL. |
| `NEXT_PUBLIC_SITE_URL` | Public site where docs live; Ask Breno answer links point here. Default `https://breno.ng`. | Your marketing site origin. |
| `COOKIE_DOMAIN` | Shares the session cookie with the landing site when both are under one parent domain, e.g. `.breno.ng`. Leave unset locally. | Your parent domain with a leading dot. |
| `NEXT_PUBLIC_SENTRY_DSN`, `SENTRY_DSN` | Error reporting (optional). | Sentry project, **Client Keys (DSN)**. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Trace export (optional). | Your OTLP collector URL. |

# Part 5: `apps/admin/.env.example`

| Variable | What it does | How to get it |
|---|---|---|
| `ADMIN_API_URL` | Origin of the Go API for the admin portal's server. Falls back to `NEXT_PUBLIC_API_URL`, then `http://localhost:8080`. | Your API URL. |
| `NEXT_PUBLIC_SITE_URL` | Where documentation links in Ask Breno answers point. Default `https://breno.ng`. | Your marketing site origin. |

The first admin is created on the API host with `./deploy.sh admin-create you@breno.ng "Your Name" operator`. Production also needs `PLATFORM_DB_PASSWORD` on the API.

# Part 6: `apps/landing/.env.example`

Nothing here is required for the marketing pages to render.

| Variable | What it does | How to get it |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | Go API origin (used after sign-in). | Your API URL. |
| `NEXT_PUBLIC_SITE_URL` | This site's canonical origin: metadata, canonical URLs, sitemap, Open Graph image. Set it in production. | `https://breno.ng`. |
| `NEXT_PUBLIC_APP_URL` | Where the app lives. After sign-in or sign-up visitors are sent here. | `https://app.breno.ng`. |
| `COOKIE_DOMAIN` | Shares the session with the app under one parent domain. Leave unset locally. | e.g. `.breno.ng`. |
| `RESEND_API_KEY` | Emails contact-form messages. Messages are always saved to the API inbox first; without a key they are saved but not emailed. | Resend, see Part 1, section 6b. |
| `CONTACT_FROM` | Sender for contact emails, on a Resend-verified domain. | e.g. `Breno <contact@breno.ng>`. |
| `CONTACT_TO` | Recipient of contact messages. Defaults to the address in `lib/site.ts`. | Your inbox. |
| `EMAIL_FROM` | Fallback for `CONTACT_FROM`. | Optional. |
| `NEXT_PUBLIC_USD_PACKS` | `1` shows USD (Stripe) packs beside naira. Off by default. | Set `1` only after Stripe is configured on the API. |

Ask Breno on the landing site has no variable of its own; it posts to `/api/ask-breno`, which forwards to `NEXT_PUBLIC_API_URL`. Model and daily limit are set on the API.
