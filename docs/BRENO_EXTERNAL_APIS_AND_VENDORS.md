# Breno External APIs & Vendor Stack — MVP vs Pre-MVP

**Status:** Vendor decision record — companion to `BRENO_VISION_AND_PRODUCT_SPLIT.md`,
`BRENO_ARCHITECTURE_WORKSPACE_MODEL.md`, and `AGENT_REFACTOR_EXECUTION_PROMPT.md`
**Audience:** AI coding agents (do not add a vendor to this stack without checking this doc
first) and the founding team
**Recommended follow-up:** formalize the LLM decision in §1 as `docs/adr/adr-011-model-
provider-strategy.md`, in the same format as the existing ADR-005 (GLM selection)

---

## 0. How to use this document

Every capability is tagged:

- `[MVP]` — required now, part of the current build
- `[PRE-MVP]` — real capability, not needed yet — do not add the vendor/integration until the
  corresponding feature phase in `AGENT_REFACTOR_EXECUTION_PROMPT.md` or
  `BRENO_VISION_AND_PRODUCT_SPLIT.md` is actually reached
- `[EXISTS]` — already implemented and verified in the `Brainers-main` codebase — do not
  re-select a vendor for this; extend what's there
- `[REJECTED]` — evaluated and explicitly decided against, with reasoning — do not re-litigate
  without new information

**Core architectural rule (unchanged from the external-tools discussion, and already how the
codebase is built):** nothing outside the relevant abstraction layer calls a third-party SDK
directly. Models go through a Model Gateway/router. Connectors implement a common `Provider`
interface. This is not aspirational — it's already the pattern in
`apps/api/internal/ai/llmrouter` and `apps/api/internal/connector`. Keep extending it, don't
bypass it.

---

## 1. AI / LLM — the decision that matters most

### 1.1 Verdict

| Role | Vendor | Status |
|---|---|---|
| Primary reasoning + extraction | **GLM (Zhipu/Z.ai), GLM-4.6** | `[EXISTS]` `[MVP]` |
| Primary embeddings | **GLM embeddings** | `[EXISTS]` `[MVP]` |
| Secondary reasoning providers | **Anthropic, Google Gemini, Qwen** | `[EXISTS]` `[MVP]` — already wired into the router, keep as fallback/specialized-task options |
| Meta Muse Spark (closed, proprietary) | — | `[REJECTED]` — see §1.2 |
| Meta Muse Glimmer (30B, open-weight, local) | — | `[PRE-MVP]` — narrow future use only, see §1.3 |

### 1.2 Why Muse Spark is rejected, not just deprioritized

Evaluated on request (founder was considering it as primary). Findings as of Sept 2026:

- **Cost:** Muse Spark is priced at **$1.25 input / $4.25 output per 1M tokens**. GLM-4.6 is
  **$0.35–0.60 input / $1.50–2.20 output per 1M tokens** depending on provider — GLM is
  roughly **2–3x cheaper**, and that gap is enforced by real price competition since GLM is
  available through 10+ independent hosts (Z.ai, OpenRouter, Fireworks, Together, Novita,
  Baseten, Cerebras). Muse Spark has exactly one seller: Meta.
- **No open weights, no self-host, no multi-provider fallback.** This directly conflicts with
  the Model Gateway principle this whole vendor strategy is built on ("models are replaceable
  intelligence engines"). Muse Spark is the one candidate on this list that structurally can't
  deliver provider portability.
- **Immature production track record.** Public API preview only since mid-2026; thin
  documented enterprise data-handling terms.
- **Trust/positioning conflict.** The Vision Document's beachhead market is regulated
  industries (BFSI, healthcare) sold on "trust is the product" and strict tenant-data
  isolation. Meta's stated monetization thesis for the Muse model family is explicitly tied to
  ads/commerce and behavioral-data integration. Routing customer Slack/email/document content
  through that stack is a hard story to tell that exact buyer, independent of API terms.

**Do not revisit this without new information** — specifically, multi-vendor hosting of Muse
Spark and a documented enterprise compliance program would be the bar for reconsidering it.

### 1.3 Where Muse *is* worth tracking

**Muse Glimmer** (30B, Apache 2.0, open weights, released Aug 2026, designed for local/
on-device agentic workflows on a single consumer GPU) is a plausible fit for exactly one
`[PRE-MVP]` feature: the Personal ambient-perception layer (screen/OCR entity extraction,
`BRENO_VISION_AND_PRODUCT_SPLIT.md` §3.2 Layer 1), where the stated product principle is
"don't automatically upload screenshots to a third-party service." Local inference on-device
is the right shape for that specific privacy requirement. **Not part of the core reasoning
stack. Not needed until the ambient-perception phase is actually scheduled.**

---

## 2. Full capability map

### 2.1 Core infrastructure

| Capability | Selected | Status | Notes |
|---|---|---|---|
| Database | PostgreSQL | `[EXISTS]` `[MVP]` | Source of truth |
| Vector search | pgvector (HNSW) | `[EXISTS]` `[MVP]` | Correct call already made — a dedicated vector DB (Pinecone/Weaviate) would be pure added cost/ops burden right now. Do not add one. |
| Knowledge graph | Neo4j | `[EXISTS]` `[MVP]` | Per ADR-003 |
| Cache | Redis | `[EXISTS]` `[MVP]` | |
| Durable workflow engine | Temporal | `[EXISTS]` `[MVP]` | Already ahead of where the original founder discussion assumed — good fit for human-approval-gated, long-running workflows |
| Object storage | AWS S3 | `[EXISTS]` `[MVP]` | Revisit **Cloudflare R2** (no egress fees) only once storage/egress cost becomes material at scale — not now |
| Auth / identity | Custom OIDC + SCIM | `[EXISTS]` `[MVP]` | Already the harder, more durable path vs. a third-party vendor (Clerk/Auth0/WorkOS) — do not add one speculatively |
| Enterprise SSO/directory sync | Custom (OIDC/SCIM) | `[EXISTS]` `[MVP]` | Revisit **WorkOS** only if a specific enterprise deal requires a directory-provisioning integration not yet supported |

### 2.2 AI / model layer

| Capability | Selected | Status | Notes |
|---|---|---|---|
| Reasoning / extraction | GLM-4.6 (primary), Anthropic/Gemini/Qwen (secondary) | `[EXISTS]` `[MVP]` | See §1 |
| Embeddings | GLM | `[EXISTS]` `[MVP]` | Don't add a second embeddings vendor without a concrete quality complaint |
| Model routing abstraction | Internal `llmrouter` | `[EXISTS]` `[MVP]` | Keep all new model integrations behind this |
| Local/on-device inference | Muse Glimmer | `[PRE-MVP]` | Ambient-perception phase only, see §1.3 |
| Agent/LLM tracing (Langfuse-style) | — | `[GAP — audit needed]` | Current observability appears infra-level (Prometheus-style metrics) rather than per-decision agent tracing (why did Breno say/do X). Given how much the trust/explainability story depends on this, **audit this before assuming it's covered**, and treat filling it as `[MVP]`-adjacent priority, not `[PRE-MVP]`, if the gap is confirmed. |

### 2.3 Productivity & enterprise integrations

| Capability | Selected | Status | Notes |
|---|---|---|---|
| Gmail, Google Calendar, Google Drive | Google APIs | `[EXISTS]` `[MVP]` | Already in the 20-connector list |
| Microsoft Graph (Outlook, Calendar, Teams) | Microsoft Graph | `[EXISTS]` `[MVP]` | |
| Slack | Slack API (Events/webhooks) | `[EXISTS]` `[MVP]` | |
| GitHub / GitLab | REST + webhooks | `[EXISTS]` `[MVP]` | |
| Jira, Linear, Asana, ClickUp | Provider APIs | `[EXISTS]` `[MVP]` | Already implemented — ahead of the founder discussion's own suggested phasing; don't let this doc talk you into re-sequencing work already done |
| Notion | Notion API | `[EXISTS]` `[MVP]` | |
| Salesforce, HubSpot, Zendesk | Provider APIs | `[EXISTS]` `[MVP]` | |
| SharePoint, OneDrive, Dropbox | Provider APIs | `[EXISTS]` `[MVP]` | |
| Zoom | Webhook handler | `[EXISTS]` `[MVP]` | Meeting-intelligence entry point already present |
| Connector write-back / Actions | — | `[GAP]` `[PRE-MVP — Phase 6 of execution plan]` | All 20 connectors are currently **read-only ingestion**. Write-back (send email, post Slack message, create Jira ticket) is explicitly scoped as its own later phase, gated by the Autonomy Ladder. |

### 2.4 Voice & meetings

| Capability | Candidate | Status | Notes |
|---|---|---|---|
| Speech-to-text | Deepgram / OpenAI Whisper | `[PRE-MVP]` | Not needed until Personal P2 (Assistant) voice work begins |
| Text-to-speech | ElevenLabs / OpenAI | `[PRE-MVP]` | Same |
| Realtime voice / meeting join | — | `[PRE-MVP]` | Meeting-intelligence phase (`BRENO_VISION_AND_PRODUCT_SPLIT.md` §4.3 E4) — Zoom webhook already gives a foothold, but live transcription/join is separate work |

### 2.5 Communication

| Capability | Candidate | Status | Notes |
|---|---|---|---|
| Transactional product email (Breno's own emails, not user's Gmail) | Resend or Postmark | `[PRE-MVP]` | No transactional email vendor confirmed yet in the repo; needed once real user-facing notifications (invites, digests) ship, but not core to the knowledge/agent MVP |
| WhatsApp | Meta/Twilio WhatsApp Business Platform | `[PRE-MVP]` | Explicitly: **do not** architect around unrestricted personal WhatsApp access. If/when built, use the officially supported Business Platform only |
| SMS / telephony | Twilio | `[PRE-MVP]` | Not a first-MVP feature per the founder discussion; agrees with vision doc's "don't build phone answering early" guardrail |
| Push notifications | FCM (Android/web) / APNs (iOS) | `[PRE-MVP]` | Tied to mobile client, which is itself `[PRE-MVP]` |

### 2.6 Document processing

| Capability | Selected | Status | Notes |
|---|---|---|---|
| PDF/DOCX/PPTX/XLSX extraction | Internal extractor (`infrastructure/extractor`) | `[EXISTS]` `[MVP]` | Already built — do not add Unstructured/Tika unless a specific format gap is found |
| OCR for scanned documents | — | `[GAP — verify]` | Check whether the existing extractor pipeline handles scanned/image-based PDFs; if not, this is a narrow, well-scoped addition rather than a new document-processing vendor |

### 2.7 Web / search intelligence

| Capability | Candidate | Status | Notes |
|---|---|---|---|
| Web search tool | Tavily or Exa | `[PRE-MVP]` | Not required for the core organizational-memory loop; relevant once agents need to research beyond ingested org data |
| Web fetch/extraction | Firecrawl | `[PRE-MVP]` | Same |
| Browser automation | Playwright | `[PRE-MVP]` | Explicitly excluded from MVP per both this doc and the vision doc's "what not to build initially" list |

### 2.8 Payments / billing

| Capability | Selected | Status | Notes |
|---|---|---|---|
| Primary payments processor | **Paystack** | `[PRE-MVP — but decide the vendor now]` | No billing integration exists yet (confirmed repo gap). Cost/market-fit call: **Paystack before Stripe** given a Nigeria/Africa-first customer base — lower fees, local rails, faster settlement. |
| Secondary/international processor | Stripe | `[PRE-MVP]` | Add only once a US/EU enterprise customer specifically requires it — don't build both on day one |
| Billing abstraction | `BillingGateway` interface wrapping the above | `[PRE-MVP]` | Same "don't couple directly to one processor" principle as the model gateway |

### 2.9 Observability, errors, analytics

| Capability | Selected | Status | Notes |
|---|---|---|---|
| Infra metrics | Prometheus | `[EXISTS]` `[MVP]` | |
| Error monitoring | Sentry | `[GAP — verify]` | Confirm whether this is already wired; if not, it's cheap, boring, and worth adding regardless of MVP/Pre-MVP status — this is infrastructure hygiene, not a feature |
| Agent/LLM decision tracing | Langfuse or equivalent, on OpenTelemetry | `[GAP — see §2.2]` | Treat as near-term priority if confirmed missing, given the trust/explainability product thesis |
| Product analytics | PostHog | `[PRE-MVP]` | Defer until there are real users to instrument; don't send private memory content into any analytics tool regardless of when this is added |

### 2.10 Security / secrets

| Capability | Selected | Status | Notes |
|---|---|---|---|
| OAuth token / credential storage | — | `[GAP — verify encryption approach]` | With 20 connectors, the repo is already managing many OAuth tokens/refresh tokens. Confirm these are encrypted at rest with proper key management (cloud KMS or equivalent) — this is a security-critical audit item, not a feature to schedule later |

### 2.11 Knowledge portability

| Capability | Selected | Status | Notes |
|---|---|---|---|
| MCP server | Internal implementation | `[EXISTS]` `[MVP-adjacent]` | Already present — per `AGENT_REFACTOR_EXECUTION_PROMPT.md` Phase 7, this needs a hardening/audit pass (workspace-scope discipline for external callers), not new build |
| SDKs (TS, Go) | Internal | `[EXISTS]` | Same — audit, don't rebuild |

---

## 3. The MVP stack (final list)

Everything below is either already built or is a same-priority gap-fill (security/observability
hygiene items). This is the complete "what the MVP runs on" list:

- **AI:** GLM-4.6 (reasoning + embeddings), Anthropic/Gemini/Qwen (secondary, via router)
- **Data:** PostgreSQL + pgvector, Neo4j, Redis, Temporal
- **Storage:** AWS S3
- **Auth:** Custom OIDC + SCIM
- **Integrations (read-only ingestion):** Google Workspace (Gmail/Calendar/Drive), Microsoft
  Graph, Slack, GitHub/GitLab, Jira/Linear/Asana/ClickUp, Notion, Salesforce/HubSpot/Zendesk,
  SharePoint/OneDrive/Dropbox, Zoom (webhook)
- **Document processing:** internal extractor
- **Portability:** MCP server + SDKs (hardening pass only)
- **Hygiene gaps to close regardless of phase:** Sentry (if missing), OAuth credential
  encryption audit, agent-decision tracing audit

## 4. The Pre-MVP list (do not build until the named phase/trigger arrives)

| Item | Trigger to revisit |
|---|---|
| Connector write-back / Actions | `AGENT_REFACTOR_EXECUTION_PROMPT.md` Phase 6 |
| Voice STT/TTS (Deepgram/ElevenLabs) | Personal P2 (Assistant) roadmap phase |
| Realtime meeting join/transcription | Enterprise E4 (Meeting Intelligence) phase |
| Transactional email (Resend/Postmark) | First real user-facing notification/invite feature |
| WhatsApp Business Platform | Explicit founder decision to prioritize the Nigeria/Africa communication channel — Business Platform only, never personal WhatsApp automation |
| SMS/telephony (Twilio) | Not before voice/WhatsApp are solid — matches the vision doc's own sequencing caution on phone-related features |
| Push notifications (FCM/APNs) | Mobile client build (itself Pre-MVP) |
| Web search/fetch (Tavily/Exa/Firecrawl) | When agents need external research beyond ingested org data |
| Browser automation (Playwright) | Explicitly excluded from MVP by both companion docs |
| Payments (Paystack, then Stripe) | Whenever monetization/billing work is greenlit — vendor choice is decided now (§2.8), implementation is later |
| Muse Glimmer (local inference) | Ambient-perception phase (Personal P4) only |
| PostHog | Once there are real users to instrument |
| WorkOS (enterprise SSO/directory sync) | Only if a specific enterprise deal requires it |
| Cloudflare R2 | Only if S3 egress cost becomes material at scale |

## 5. Rejected / do not build

| Item | Why |
|---|---|
| Meta Muse Spark as primary or secondary LLM | See §1.2 — cost, no provider portability, immature, trust-positioning conflict |
| A dedicated vector DB (Pinecone/Weaviate) | pgvector already does this correctly and cheaply |
| A third-party auth vendor (Clerk/Auth0/WorkOS) as a default | Custom OIDC/SCIM already built and working |
| Unrestricted personal WhatsApp automation | Not officially supported, not a safe architecture to promise |
| Building both Stripe and Paystack on day one | Pick Paystack first per market fit; add Stripe only on demand |

---

## 6. Suggested next artifact

Formalize §1 (the LLM decision) as `docs/adr/adr-011-model-provider-strategy.md`, matching the
existing ADR-005 format (Status/Date/Deciders/Context/Decision/Rationale/Trade-offs), so the
Muse Spark rejection has the same durable, citable record as the original GLM selection.
