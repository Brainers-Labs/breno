# ADR-015: Connections through self-hosted Nango, long-tail tools through MCP (implements Master Documentation ADR-004)

**Status:** Accepted (2026-09-25); implementation in Phase 4.

## Context

- **The goal:** Breno targets **1,000+ connectors**.
- **What the docs chose:** the Master Documentation (ADR-004, 09_CONNECTORS_AND_MCP) already
  chose **Nango** for connections and authorization, **MCP** for interoperability, and **native connectors** only for
  strategic systems.
- **What the repo does today:** it hand-builds about 20 provider adapters, its own OAuth flow and token refresh. The
  docs rule that out ("Breno should not attempt to hand-build 1,000 integrations").
- **A correction:** the audit report wrongly listed "Nango vs Composio" as open. It was already decided.

"1,000+ connectors" needs three different things:

| Need | What it means |
|---|---|
| **Connect** | OAuth or API-key flows, token storage and refresh, and per-workspace connections for 1,000+ apps |
| **Call** | Make authenticated API requests to any of them |
| **Tools** | Ready-made, described operations ("create issue", "send message") an agent can pick and the policy can govern |

## Options evaluated (2026-09-25)

**Nango** (Elastic License 2.0, source-available and self-hostable):

| | Free self-hosted | Enterprise self-hosted / Cloud |
|---|---|---|
| Auth for 1,000+ APIs (OAuth, API key, JWT, basic, MCP auth), token refresh, Connect UI | ✅ | ✅ |
| Proxy: authenticated calls to any connected API | ✅ | ✅ |
| Pre-built syncs, actions, tool templates (7,000+), webhooks, MCP tool calls | ❌ | ✅ |
| RBAC, MFA and audit in Nango's dashboard | ❌ | ✅ (Breno has its own) |

**Hermes Agent** (Nous Research, MIT):
- **How it connects apps:** through **MCP servers**, from a curated catalog that's disabled by default. It uses the MCP SDK's OAuth 2.1 PKCE flow, with tokens persisted locally and API keys kept in `config.yaml`.
- **Integration surface:** about 50 points, mostly messaging gateways and model or tool providers.
- **Why it's not the answer here:** it's a personal-agent design with no multi-tenant connection vault and no catalog of 1,000+ app auth configurations. It's the right reference for *MCP connection UX*, but not a connection layer for Breno.

## Decision

1. **Connect and Call: self-hosted Nango, free edition, from day one.**
   - Nango owns the OAuth handshakes, token storage and refresh, and the Connect UI for 1,000+ APIs.
   - Breno stores a per-workspace **connection ID** (plus the provider config key), never the third-party tokens.
   - Nango runs in our own infrastructure (the same Kubernetes as the API, with its own Postgres database and Redis), so tokens and data residency stay with us.
2. **Tools: two tiers, both governed by Breno.**
   - **Core tools** (the connector roadmap in 09 §10: Google Workspace, Slack, GitHub, Jira/Linear, calendar and email) are Breno-defined actions executed through **Nango's proxy**. Each is registered with its risk and runs through `actionpolicy` → approvals → audit (Phase 2). No per-app code beyond the action's request mapping.
   - **The long tail** uses **MCP**: Breno's tool broker connects to the vendors' remote MCP servers, with Nango handling MCP auth where it applies. Discovered tools must be granted per agent, get a registered risk (the default is *high*, unknown tools are never auto-allowed), and go through the same policy and approvals (09 §4: "do not expose every tool automatically"). This is the Hermes pattern (catalog, a setup card, OAuth PKCE), made multi-tenant and governed.
3. **Sync** for the core providers uses Breno's existing scheduler and ingestion pipeline, calling provider APIs through Nango's proxy. Nango syncs and webhooks aren't needed.
4. **Upgrade path, not a rewrite.** Breno talks to Nango through one client, so moving to **Enterprise self-hosted** (pre-built tool templates, syncs, webhooks) or Cloud is a configuration and licence change. We'd do it when tool breadth, rather than auth breadth, becomes the bottleneck, or when a customer's compliance requires it.
5. **Native connectors** stay only where 09 §5 justifies them. The existing hand-built adapters are retired as each provider moves to Nango.

## Consequences

- **Licence:** Nango is under the Elastic License 2.0. Using it inside Breno is permitted. What's prohibited is offering Nango itself to third parties as a hosted service, or bypassing its licence keys. A legal read is recommended before general availability, but it doesn't block building.
- **Operations:** we run the Nango server (and its runner), Postgres and Redis. Securing the token store is our responsibility, handled with the same controls as the rest of the platform. Running it at scale — replicas, sizing, backup and what a restore requires — is covered in [`docs/operations/NANGO_SCALING.md`](../operations/NANGO_SCALING.md).
- **Phase 4 scope:**
  - the Nango deployment in local, CI and Kubernetes environments
  - a Nango client plus a `ConnectedExecutor` backed by its proxy (the seam from Phase 2)
  - Connect UI flows on the web
  - migrating the core providers
  - an MCP client in the tool broker with per-agent grants and risk registration
  - routines

## Implementation notes (Phase 4 step 1, 2026-09-25)

- **Ownership lives in Breno, not in Nango.** A Connect session is opened for the workspace (`organization.id`) and the person connecting (`end_user.id`). `POST /integrations/sync` records only the connections Nango lists for that workspace, as `connectors` rows with `auth_backend = 'nango'` (migration 080). Actions resolve a connection through those rows, so one workspace can never use another's connection even if Nango is misconfigured.
- **Native and Nango rows are kept apart.** Native connector management and sync only see `auth_backend = 'native'` rows, and a CHECK constraint keeps the two shapes well formed.
- **The Connect UI must be told where the server is.** Self-hosted `connect_link`s omit `apiURL`, so the UI calls Nango Cloud and reports "session expired". The client appends `apiURL=NANGO_PUBLIC_SERVER_URL` (Nango's frontend SDK does the same).
- **Nango verifies credentials before saving.** API-key providers with a verification endpoint (GitHub tokens, for example) reject fake keys in Connect. End-to-end tests use a provider without verification, or a real token.
- **Imported connections carry no workspace.** In 0.71.10, `POST /connection` ignores `end_user`, so an imported connection is never attributed to a workspace by sync. Connect is the only supported way to add one.

## Implementation notes (Phase 4 step 4, 2026-09-28): sync through the proxy

- **Native connectors read over Nango connections unchanged.** `nango.ProxyTransport` rewrites a provider's own API calls (`https://api.github.com/repos/…`) into Nango proxy calls for one connection, so the existing GitHub, Slack, Google Drive, Notion, Linear and Jira connectors sync with no auth code of their own. Each has a small `UseProxy` hook, and Jira addresses its site through Atlassian's gateway (`/ex/jira/{cloudId}`).
- **Verified against Nango 0.71.10.** Path and query are forwarded; upstream status codes and response headers (for example `Link`) come back unchanged. Only headers prefixed `Nango-Proxy-` reach the provider, so the transport prefixes provider headers such as `Notion-Version` and `Accept`, and drops the provider's own `Authorization`. Requests to any other host are refused, never sent.
- **Private outbound URLs are refused by Nango** (`base_url_override_not_allowed`): the proxy can't be pointed at internal services.
- **Gmail sync is new** (it was a stub). It reads only mail matching a required search filter, and needs the restricted `gmail.readonly` scope, which is opt-in (`GOOGLE_MAIL_READ=true` in `nango-setup`).
