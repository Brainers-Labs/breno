# Session Handoff - 2026-11-15

**Status:** day closed. Scope pivot documented; harness options evaluated; no
production code merged.

---

## 1. What changed today

Breno moved from the Knowledge Preservation MVP to the **Company OS**:

- New plan of record: `docs/product/COMPANY_OS_SCOPE.md`.
- Decision record: `docs/product/DECISIONS-2026-11-15.md` (D1-D15).
- ADR: `docs/adr/adr-021-company-os.md`.
- `AGENTS.md`, `README.md`, `docs/ENGINEERING_PRINCIPLES.md` and the MVP
  inventory now point to the new scope; the MVP docs are historical.
- The "hidden, not deleted" policy is replaced by "surfaced in stages behind
  `company_os`".

Key decisions:

- D2: critical actions need human approval; R3+ (money/HR/contracts) need two
  people; code changes are PR-only and never merged by an agent.
- D3: persistent memory lives on Breno's server; devices hold cache/working
  data only; custom deployment is customer-hosted.
- D4: people (Google/Microsoft directory) and customers (HubSpot/Salesforce)
  are the first systems of record.
- D7: coins for individuals, per-seat teams with agent slots, annual custom
  deployment.
- D10: DSH is the first execution kernel; Breno is the control plane.
- D14: OpenCode runs coding employees; DSH runs document employees; both sit
  behind the same adapter contract.
- D15: what "done" means for the first sellable release.

---

## 2. Harness work

### DSH

- Evaluated the installed DSH `0.2.2-rc.1`.
- Public packages are MIT/BSD; `libreoffice-kit` is MPL-2.0.
- **Blocker:** the full runtime is not installable from public npm -
  `@deepseek-ai/dsh-headless` needs `@deepseek-ai/dsh-code-runtime-worker`,
  which returns 404. The desktop installer bundles it.
- The installed desktop app is ~681 MB (203 MB `app.asar`, 235 MB executable,
  243 MB unpacked).
- Built `harness/dsh/breno.patch.yml`; it mounts `@deepseek-ai/dsh-mcp-client`
  against Breno's MCP endpoint.
- DSH headless starts a session but fails at the model call:
  - API-key route: `MISSING_CREDENTIAL`.
  - Account route: `ACCOUNT_SIGN_IN_REQUIRED` (CLI cannot use the desktop login).
- No `DEEPSEEK_API_KEY` is present in this environment, so the live tool call
  was not exercised end to end.

### Breno MCP

Verified live against the local API:

- `initialize` works.
- `tools/list` returns 5 read tools: `search`, `fetch`, `list_documents`,
  `list_sources`, `read_document`.
- `tools/call search` returns valid JSON.

### OpenCode

- Current repo: `anomalyco/opencode` (formerly `sst/opencode`), **MIT**.
- `opencode-ai/opencode` is archived; do not start there.
- Monorepo has `packages/core` (agent, session, tool, permission, MCP, skill,
  provider, SQLite), `packages/server` (headless HTTP + OpenAPI + SSE),
  `packages/sdk`, `packages/protocol`, `packages/plugin`.
- Server supports sessions, messages, abort, fork, summarize, revert,
  permission responses, MCP status/add.
- Permission engine: ordered `{action, resource, effect}` rules,
  `allow|deny|ask`, shell scanner, per-agent rules, `once|always|reject`.
- Gaps for Breno: SQLite/single-user, coding-specific tools/prompts, no
  company model/memory/approvals hierarchy/budgets/billing/audit, no
  office/image/video/voice.

### Chosen path

OpenCode runs coding employees; DSH runs document employees; both implement the
same `harness.Adapter` contract. If OpenCode needs a fork, fork `core` + `server`
+ `sdk` + `protocol`; keep DSH as the document runtime. Do not build a third
loop.

---

## 3. Documents created

| Document | Purpose |
|---|---|
| `docs/product/COMPANY_OS_SCOPE.md` | New plan of record |
| `docs/product/DECISIONS-2026-11-15.md` | Decisions D1-D15 |
| `docs/product/HARNESS-DSH-EVALUATION-2026-11-15.md` | DSH capabilities, licensing, fit |
| `docs/product/HARNESS-BOILERPLATE-OPTIONS.md` | OpenCode/OpenHands/Goose comparison, build plan |
| `docs/product/DSH-RUNTIME-RISKS.md` | Risk register and upgrade gate |
| `docs/product/C0-IMPLEMENTATION-PLAN.md` | C0 work packages and order |
| `docs/adr/adr-021-company-os.md` | ADR for the scope pivot |
| `docs/reports/company-os-gap-assessment-2026-11-15.md` | Gap assessment |
| `harness/dsh/breno.patch.yml` | DSH profile patch |
| `harness/dsh/README.md` | Spike instructions and vendoring status |
| `harness/dsh/profiles/{headless,sdk}` | Profile templates |

Updated: `AGENTS.md`, `README.md`, `docs/ENGINEERING_PRINCIPLES.md`,
`docs/mvp/feature-inventory-and-milestones.md`.

---

## 4. What is not done

- No production code, migration, API or UI change.
- No OpenCode fork or spike yet.
- No DSH runtime image; no installer-based build.
- No model key, so no live harness session.
- No commit (owner did not ask).
- Legal review of the private DSH runtime and LibreOffice is still open.

---

## 5. Next actions

1. Set `DEEPSEEK_API_KEY` (or OpenAI/Anthropic/Gemini/OpenRouter/Ollama).
2. Run **WP0a** (DSH) and **WP0b** (OpenCode) spikes:
   - one session;
   - one Breno MCP tool call;
   - one permission ask/respond;
   - abort/resume;
   - compare time-to-session, bridge quality, office support, legal risk,
     team familiarity, fork cost.
3. Record the spike results and any fallback in D14.
4. Start **WP1**: migration 111 (`agent_sessions`, `agent_events`,
   `agent_jobs`), `internal/harness` types, fake adapter test.
5. Start **WP2**: `company_context` MCP tool, then `propose_action` /
   `request_approval` / `approval_status`.
6. Start **WP3**: Approvals Inbox.

---

## 6. Open questions

- DSH private runtime: can Breno redistribute it to customers, or is it
  internal/hosted only? Legal review.
- OpenCode fork vs sidecar: fork for ownership, sidecar for speed.
- Office/document runtime: DSH office skills, LibreOffice service, or a
  separate document service?
- First coding repo and GitHub App scopes.
- Model key ownership for the local spike.

---

## 7. Verification notes

- Local API/web were up during the MCP smoke (`/api/v1/auth/login`,
  `/api/v1/mcp/tokens`, `/mcp`).
- DSH patch composition was checked with
  `dsh --profile headless --patch harness/dsh/breno.patch.yml --dump-config`.
- DSH headless was run twice; both attempts failed at the model call, not at
  MCP activation.
- OpenCode metadata/license/architecture were read from GitHub and the docs;
  no OpenCode build was run.
- No secrets were written to the repository. Token creation was local and
  short-lived; values were not printed into files.

---

*Day closed. Start the next session at `AGENTS.md` -> scope -> decisions ->
boilerplate options -> C0 plan.*
