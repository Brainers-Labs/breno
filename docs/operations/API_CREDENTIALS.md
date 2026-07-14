# Platform API & Credential Map

Every external API the platform consumes or will consume, where to obtain
each credential, what it costs, and how it enters the system. Secrets never
live in this repo: local dev uses gitignored `.env` / `keys.md`; production
uses the deployment's secret store. Connector credentials at rest are
AES-encrypted once the credential-encryption change lands (see
`CREDENTIAL_ENCRYPTION_KEY` in ON_PREM.md).

## 1. Identity & login (login/registration page)

Current state: email + password (register/login/refresh), single-use
password-reset tokens (031), and a generic **OIDC authenticator** (H1.3)
configured by `OIDC_ISSUER` + `OIDC_CLIENT_ID` with a BFF route at
`apps/web/app/api/auth/oidc/login`. Social logins below are additions to
that surface.

| Provider | Protocol | Where to get it | Cost | Notes |
|---|---|---|---|---|
| **Google Sign-In** | OIDC (standard) | [console.cloud.google.com](https://console.cloud.google.com) → APIs & Services → OAuth consent screen (External) → Credentials → *OAuth Client ID (Web application)*. Set authorized redirect URI to `https://<app>/api/auth/oidc/callback` (and localhost for dev). | Free | Cleanest add: issuer `https://accounts.google.com` rides the existing OIDC path — config, not code. Publish the consent screen to lift the 100-test-user cap. |
| **GitHub Login** | OAuth2 (NOT OIDC) | [github.com/settings/developers](https://github.com/settings/developers) → *OAuth Apps* → New OAuth App (org-owned under Brainers-Labs). Callback `https://<app>/api/auth/github/callback`. | Free | GitHub issues no ID token — needs a small adapter: exchange code, then `GET /user` + `GET /user/emails` (scope `read:user user:email`). ~a day of work incl. account-linking rules. |
| **Sign in with Apple** | OIDC-ish (JWT client secret) | [developer.apple.com](https://developer.apple.com) → Apple Developer Program → Certificates, IDs & Profiles → App ID + **Services ID** + Sign in with Apple key (`.p8`). Domain verification required. | **$99/yr** | Client secret is a JWT you mint from the `.p8` key, max 6-month validity (needs rotation automation). Users can hide their email (private relay). Only *required* by App Store rules if we ship an iOS app with other social logins — recommend deferring until then. |
| **Enterprise SSO** (existing) | OIDC + SCIM | Customer's IdP (Okta, Entra ID, Auth0): they issue issuer URL + client ID | Free to us | Already supported via `OIDC_ISSUER`/`OIDC_CLIENT_ID`; SCIM foundation for provisioning (H1.3). This is the enterprise-sales path — social login is for self-serve. |

**Login-adjacent gap (blocking for production, independent of social login):**
password-reset issues tokens but **no email ever sends** — there is no SMTP
integration. Get one of:

| Option | Where | Cost | Note |
|---|---|---|---|
| **Resend** | resend.com | free tier 3k/mo | fastest DX, one API key |
| **AWS SES** | AWS console → SES | ~$0.10/1k | cheapest at scale, needs domain verification + sandbox exit |
| **Postmark** | postmarkapp.com | paid, generous trial | best deliverability reputation |

All need DNS: SPF + DKIM records on the sending domain (which also waits on
the product-name/domain decision).

## 2. AI providers (the only traffic that must leave an on-prem install)

| Purpose | Provider | Where | Env |
|---|---|---|---|
| Generation (`qwen-plus`) + embeddings (`text-embedding-v3`, 1024-dim) | Alibaba DashScope — **international endpoint only** (mainland 401s our key) | [dashscope console](https://dashscope.console.aliyun.com) → API keys; billing on the intl account | `QWEN_API_KEY`, `QWEN_API_BASE=https://dashscope-intl.aliyuncs.com/compatible-mode/v1` |
| Generation fallback (optional, H3.4 routing) | Anthropic | [console.anthropic.com](https://console.anthropic.com) → API keys | `ANTHROPIC_API_KEY`, `ANTHROPIC_MODEL` |
| Air-gapped alternative | any OpenAI-compatible endpoint (vLLM, Ollama, TGI) | self-hosted | point `QWEN_API_BASE` at it (see ON_PREM.md) |

Embedding-model changes require re-embedding (1024-dim contract with the
HNSW index) — re-run the backfill and the load-ladder regression after any
swap.

## 3. Connectors (knowledge acquisition)

A connector is an API client by definition; each needs a credential from
the target service, stored via `POST /connectors/{id}/credentials`.

**Live today (credentials in gitignored keys.md):**

| Connector | Credential | Where |
|---|---|---|
| GitHub | fine-scoped PAT (`repo` read is enough — current one is over-scoped, narrow at next rotation) | github.com → Settings → Developer settings → Tokens |
| Google Drive | service-account JSON; share the folder with the SA email | console.cloud.google.com → IAM → Service Accounts (+ enable Drive API) |
| Slack | bot token (`xoxb-…`), app-level config; `/invite` the bot per channel | api.slack.com/apps |

**Token-tier (minutes to obtain, free; recommended build order):**

| Connector | Credential | Where |
|---|---|---|
| Asana | Personal Access Token | app.asana.com → My Settings → Apps → Developer console |
| HubSpot | Private App token | developers.hubspot.com → account → Private Apps (scopes: crm.objects read) |
| Notion | Internal integration token; share pages with the integration | notion.so/my-integrations |
| Linear | API key | linear.app → Settings → API |
| GitLab | Personal Access Token (`read_api`) | gitlab.com → Preferences → Access Tokens |
| ClickUp | API token | app.clickup.com → Settings → Apps |
| Sentry | Org auth token | sentry.io → Settings → Auth Tokens |
| Zendesk | API token + subdomain (trial instance works) | <subdomain>.zendesk.com → Admin → Apps & Integrations → API |
| Datadog | API key + Application key | app.datadoghq.com → Organization Settings |

**OAuth/tenant-tier (heavier setup):**

| Connector | What it takes |
|---|---|
| SharePoint / Teams / OneDrive / Outlook | ONE Entra app registration covers all four (Microsoft Graph): portal.azure.com → App registrations; admin-consented application scopes (`Sites.Read.All`, `Files.Read.All`, …); free M365 developer tenant for testing |
| Salesforce | free Developer Edition org + Connected App (JWT bearer or client credentials) |
| Jira / Confluence | Atlassian API token (id.atlassian.com → Security) for cloud; OAuth app for marketplace-grade |
| Zoom | Server-to-Server OAuth app (marketplace.zoom.us); transcripts need paid plans |
| Gmail | Google OAuth **restricted scopes** — Google security review required; park unless a customer demands it |
| BambooHR | API key, but no free tier (trial subdomain only) — park |
| Dropbox | scoped app + token (dropbox.com/developers) |

**Catalog honesty rule:** providers without a real client stay visibly
"(coming soon)" / non-connectable. Stub or demo providers must never accept
a credential and report healthy while syncing nothing (or worse, synthetic
data).

## 4. Operations & observability (all optional, all free-tier-viable)

| Purpose | Env / where |
|---|---|
| Distributed tracing (H5.2) | `OTEL_EXPORTER_OTLP_ENDPOINT` — Grafana Cloud, Honeycomb, or self-hosted Tempo/Jaeger; no-op when unset |
| Metrics/alerts (H5.1) | self-hosted Prometheus + Grafana (in-repo config, no external API) |
| Off-site backups | any S3-compatible bucket if desired; `scripts/backup.sh` is local-disk by default |
| CI secret scanning | gitleaks pinned CLI — deliberately license-free (the GitHub Action wrapper needs an org license) |

## 5. Handling rules (unchanged, restated)

1. Secrets enter via `.env` / `keys.md` (gitignored) locally, secret store in prod — never the repo (CI gitleaks enforces).
2. Minimal scopes; the live GitHub PAT should be narrowed to `repo` at next rotation.
3. Rotation via `POST /connectors/{id}/credentials`; JWT_SECRET and CREDENTIAL_ENCRYPTION_KEY rotations are breaking events — plan them.
4. Every credential-bearing integration must pass a live sync/login proof before its PR merges.
