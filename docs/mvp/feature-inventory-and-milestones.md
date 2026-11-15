# Breno MVP — Knowledge Preservation & Portability

> **Historical document. Superseded 2026-11-15.**
> The owner moved Breno from the Knowledge Preservation MVP to the Company OS.
> The current plan of record is
> [`docs/product/COMPANY_OS_SCOPE.md`](../product/COMPANY_OS_SCOPE.md), and the
> decisions are in
> [`docs/product/DECISIONS-2026-11-15.md`](../product/DECISIONS-2026-11-15.md).
> Keep this document for the audit trail; do not use it to decide scope.

**Promise:** *Your knowledge stays with you.*
**Audit date:** 2026-10-06, branch `cyndra-replica` (after the Cyndra UI replica work). Every status below was
verified by reading the code path (handler → service → repository → web page/BFF), not from docs.
Backend checks at audit time: `go build` / `go vet` clean, 93 Go test packages pass on a fresh DB with all
87 migrations; web source type-checks; `gofmt` reports 39 unformatted files (CI format step is red).

**Re-audit:** 2026-10-09, after phases 7, 8, 9 and 10 landed. The rows below carry their original audit text
with each phase's fix folded in; where a row says ✅ P7/P8/P9/P10 it was changed by that phase. The milestone
summary and the acceptance tables under it are the honest standing *now*, and M10's own criterion 6 — "M1–M9
acceptance criteria met" — is the one that decides whether the MVP is done. Read the remaining text, not the
icon: several rows are ✅ for the feature and still carry a caveat that matters.

## Scope

**In the MVP:** capture, preserve, organize, retrieve, understand, export and carry knowledge across tools —
including the MCP layer, APIs, source connections, ingestion, sync, provenance, permissions and portability,
with a target of 1,000 connected sources.

**Hidden from the UI (kept intact in code):** agents, routines, workflows and approvals, skills and Teach Breno,
artifacts, brand profiles, business brains, commitments/proactive briefings, action drafting and connector
actions, plugins, event triggers. Their routes redirect to `/knowledge`; their backend stays, untouched and tested.
The broader vision appears only in positioning copy.

## Progress log

- **Phase 1 — Focus (done, 2026-10-06, `48369d7`).** MVP navigation and positioning; hidden surfaces redirect to `/knowledge`; built the missing `/chat`, `/team`, `/audit`, `/analytics`, tabbed `/settings`, `/connect-ai` (token screen reachable for the first time) and `/export`; Memory tabs; CI format check green.
- **Phase 2 — Stop the leaks (done, 2026-10-06).** One shared read rule (spaces + sensitivity labels, role grants included) enforced in every retrieval arm, the graph arm, memory recall, citations, MCP list/read/ask/export, REST export/share and bulk actions; MCP tokens die with membership, erasure, revocation or workspace deletion; hash dedupe scoped to the workspace (duplicate flagged, failed duplicate reprocessed); role + space checks on every knowledge mutation and managers-only source management; production refuses to boot without RLS enforcement, a non-superuser DB role and a credential encryption key. Proven by integration tests against Postgres (each fails when its rule is removed) and live checks.

- **Phase 3 — Reliable capture (done, 2026-10-06).** Unicode filenames and titles (storage paths generated server-side); PPTX, XLSX, CSV, HTML, audio (transcribed) and scanned-PDF (OCR) uploads up to 25 MB with limits shown in the UI; links branch on what they serve (PDF/Office/audio links extracted, unsupported types refused before queuing) and are normalised for dedupe; jobs claimed with SKIP LOCKED by a bounded worker pool, automatic retry with backoff, a lease reaper, manual retry that re-fetches links; items are searchable even when enrichment fails, re-indexing leaves no stale chunks; real status, failure reasons and Retry on the Knowledge page; web voice and photo capture page; extension screenshots work and are scoped to the token's workspace; Zoom meetings routed per workspace; iOS and Android save captures into Knowledge and no longer show Approvals or commitments. Verified with the full Go suite (95 packages) on a fresh DB, web build, iOS (24) and Android (40) unit tests, and a live upload.

- **Phase 4 — Complete knowledge model (done, 2026-10-07).** Every item has an owner (set on every create path), source type and original file metadata; private items ("Only me") readable only by their owner through the shared read rule; owners delete their own items; rename, sensitivity (only labels you're cleared for, via a clearance endpoint) and visibility (owner only) from one item page at `/knowledge/:id`; trash with 30-day restore and a purge that removes all derived data (20 tables, files, graph) unless under legal hold; note versions with restore; dedupe and the quiz review list no longer reach items the caller can't read. Verified with the full Go suite (96 packages), web build and a live lifecycle run.

- **Phase 5 — Provenance & sync (done, 2026-10-08).** Synced items carry connection, external id, source URL, author and timestamps (shown on items and in every citation); source edits update the same item with a version, source deletions trash it for 10+ providers (never on partial listings); removing a connection keeps items by default; providers declare what they ingest, verified by test; server-side catalog with "Brings knowledge in"; reconnect keeps the same connection; durable Postgres sync queue (SKIP LOCKED + leases, no leader, per-tenant/provider caps, round-robin fairness, backfill across batches, Retry-After, permanent-vs-transient errors, PartiallyFailed, retention), sync metrics + Grafana panels, Slack/GitHub signed webhooks that queue a sync in seconds, a load-test harness (100-connection run p95 lag 1.7s; 1,000 connections at 60× hourly frequency p95 4.8s small / 18.8s for a 500-connection workspace). Verified with the full Go suite (97 packages, twice on fresh DBs), web build and a live boot.

- **Phase 6 — MCP & API (done, 2026-10-08).** Streamable HTTP MCP server at `/mcp` (protocol 2025-06-18, sessions, Origin checks, isError results, works across replicas) with real tools — search, fetch, list_documents, list_sources, ask, export, capture_note/capture_url (new write scope), document resources — all under the shared read rule; simulated demo tools deleted; CLI bridges stdio with a scoped token; OAuth 2.1 + dynamic client registration so Claude.ai and ChatGPT can add Breno by URL; the same personal tokens on a 15-operation REST API with scopes, rate limits and audit; full OpenAPI schemas with drift tests; Go/TS SDKs. Verified with the full Go suite twice (98 packages), web build, SDK and CLI tests, and a live MCP session (discovery → initialize → capture_note → search → fetch → end session).

- **Phase 7A — Export v2 (done, 2026-10-09).** The export is no longer a synchronous request that rebuilds text from evidence spans. `internal/application/portability` (new `collect.go`, `format.go`, `frontmatter.go`, `writer.go`, `jobs.go`, `inline.go`) collects everything the caller may read — items with tags, collections, space, owner, visibility, sensitivity and provenance; their current full text and superseded versions; original uploads byte-exact; memory, decisions and the graph edges backed by the exported items — and streams it as a v2 ZIP (`bundle.json`, `markdown/`, `files/`, `memory/`, `decisions/`, `graph/`, `checksums.sha256`), documented in `docs/api/export-format.md`. Migration 095 adds `export_jobs`, claimed with FOR UPDATE SKIP LOCKED under a lease exactly like `processing_jobs`, with a reaper, a 7-day expiry sweep, and 3-running/10-a-day limits. API: `POST /knowledge/exports`, `GET /knowledge/exports[?scope=workspace]`, `GET /knowledge/exports/{id}`, `GET /knowledge/exports/{id}/download` (audit-logged; a job that is not the caller's is a 404), `DELETE /knowledge/exports/{id}`, and member-callable `POST /me/data-export`. A whole-workspace job is owner/admin only. The old sync routes and the MCP `export_knowledge` tool now go through the same collector and writer, so the formats cannot diverge; both are capped at 500 items, past which the caller is given a job. The Export page shows "Export everything" / "My knowledge", a polling jobs list with Download and Cancel, "Download my data", and the quick downloads. Two latent bugs surfaced and were fixed: the entity and relationship list queries scanned nullable `description`/`source_text`/`chunk_id` into plain strings, so an item extracted without them failed the whole export. Verified with the full Go suite (99 packages, twice on fresh DBs), a mutation check (dropping the read predicate from the export makes the scope test fail on all three withheld markers), and `gofmt`/`go vet`. Import and round trip (7B) and self-service deletion (7C) remain.

- **Phase 7 — Portability (done, 2026-10-09, `1c66950`).** An archive goes both ways and a deletion deletes all of it. Import reads three shapes — a Breno bundle (metadata restored, not re-derived: tags, collections, space, sensitivity, timestamps, owner by email, provenance), an Obsidian/plain Markdown vault, and a Notion export — auto-detected by what cannot be wrong; `import_jobs` (096) runs it asynchronously on the export's leasing idiom and the job row *is* the report (created/updated/skipped plus warnings for a downgraded sensitivity or an unmappable owner); identity is provenance, so a re-import updates rather than duplicates, and the round trip A → B → A is a test. `DELETE /me` is self-service with typed-email confirmation (plus an authenticator code under MFA) and a `GET /me/deletion` preview of what would happen and what blocks it; every one of the 88 `org_id` tables now cascades from `organizations` by migration 097 (`TestEveryOrgTableCascades` fails by name for a table added without one), so workspace purge is a single `DELETE FROM organizations` that storage, Neo4j and Redis sweeps follow, recorded in an append-only `deletion_receipts` row. Fixed on the way: `PurgePrivateItems` had an inverted guard and silently purged nothing. Verified with the full suite on a fresh DB (101 packages, 0 FAIL), `npx tsc --noEmit` and `npm run build`.

- **Phase 8 — Retrieval quality (done, 2026-10-09, `a146663`).** The keyword arm was one `ILIKE` of the whole question; it is now a generated `tsvector` column (migration 098) ranked by `ts_rank_cd`, normalised into the semantic arm's 0..1 range, with a `pg_trgm` fallback for identifiers full-text search cannot see (`INC-4471` is two lexemes, so `4471` matched nothing). The precise `websearch_to_tsquery` is OR-ed with the query's content words, both halves measured. Filters moved out of the HTTP layer into each arm's SQL so top-K is computed after filtering, and they plumb through `/search/query`, `/search/ask` and its stream, MCP search, the token REST API and both SDKs; results carry title, url and source so a passage is citable alone. Fusion is switchable and the A/B is a test: reciprocal-rank fusion ranks better on this corpus and is deliberately **not** shipped, because it changes the scale the evidence-first refusal guard reads — at its floor it answered 22 of 48 answerable questions against weights' 26, so `Fusion.EvidenceFloor()` gives each mode a floor in its own units. New eval gate: a 60-document seeded corpus and 55 questions through the real pipeline with a deterministic local embedder (no API key in CI) — hit@3 83.3%, MRR 0.757 against floors of 80% and 0.65 — run nightly against the real provider with the gate off; numbers in `docs/baselines/retrieval-quality.md`.

- **Phase 9 — Scale (done, 2026-10-09, `48013bc`).** (9A) Connector manifests declared each provider's published rate limit and nothing read it; a sync job now books a token against a bucket keyed by (provider, org) and (provider, global) in Redis — per-process would hand every replica its own allowance — and a spent budget defers the job via `next_attempt_at` without counting an attempt, so a busy provider slows syncs rather than failing them; a Redis failure allows the call and says so. The Lua script and its Go reference are held to the same policy by a test against a real Redis, added to CI. (9B) Two Nango replicas behind `nango-service` with a rolling strategy, readiness on `/ready`, a PodDisruptionBudget and raised CPU requests, with what was and was not verified written up in `docs/operations/NANGO_SCALING.md`; `POST /api/v1/integrations/nango/webhook` records a connection the moment authorization finishes and queues its first sync (both of Nango's signature schemes accepted, every delivery refused when no key is configured), routing by (provider-config-key, connection-id) through `connector_webhook_routes` recorded in the same statement that creates the connector — the reconcile sweep drops to hourly as the backstop. (9C) `cmd/loadtest` seeds the 1,000-connection shape and runs N replicas of the real scheduler and worker pool over the real Postgres queue against a fake provider that injects 429s and 502s, with a simulated rolling restart and a `-gate` exit code; nightly-eval.yml runs a reduced 100-connection job so a scheduling or fairness regression fails the build — and the **full 1,000-connection acceptance run was executed on 2026-10-09 and failed its gate** (p95 schedule lag 327.66 s against a 300 s budget, 500 jobs past the 2-minute job timeout, with throughput otherwise intact; the run also skipped the Nango proxy and the host suspended mid-run). (9D) Per-message items for the providers that have them, Slack `message_deleted`/`message_changed` applied to the one message they name, Drive's Changes API cursor with a same-second tie-break, a native OAuth reconnect carrying the connector id in its signed state, and cap-aware deletion propagation so a provider that stops listing something cannot make Breno delete it. Full suite: 102 packages ok, 0 failures.

- **Phase 10 — Production readiness (done, 2026-10-09).** (10A) Row-level security was on 28 tables and the database had no opinion about the other 63 that carry a tenant column; migration 100 puts the same forced policy on the 43 whose access is genuinely single-workspace and names the 20 that are deliberately exempt with the reason each cannot have one (global work queues a replica claims across workspaces, lookups that resolve the tenant in the first place, `feature_flags` where `org_id IS NULL` means global). `TestRLSCoversEveryTenantTable` walks `pg_class` and fails by name if a tenant table is neither covered nor exempt, and checks the exemption list in both directions so it cannot rot. CI now runs the entire suite a second time as `brainers_rls_test` (NOSUPERUSER NOBYPASSRLS) with `DB_RLS_ENFORCE=true` — the run that makes the policies load-bearing rather than decorative. (10B) `cmd/migrate` applies migrations as a separate step behind `pg_advisory_lock(0x6272656e6f)`, run in k8s by a privileged job so the app role no longer needs DDL; `MIGRATE_ON_START` is true only in development, and the API refuses to serve against a schema behind the binary. (10C) The backup cronjob no longer dumps as `brainers_app` into an emptyDir — it dumps as a privileged role into object storage, age-encrypts, prunes, and a verify job reads the object back and restores it into a scratch database; Neo4j and MinIO steps are in `docs/operations/DISASTER_RECOVERY.md`, and the drill that was actually executed — Postgres and object storage, five counts matched, three failure paths confirmed to fail loudly — is recorded in `docs/runbooks/restore.md`. (10D) A real end-to-end suite under `apps/web/e2e-live` with no mock, no fixture and no route interception anywhere: a real form sign-up, an upload that becomes searchable, retrieval, opening the cited source in a browser, a real ZIP export downloaded and inspected, account deletion proved by the login stopping, and an MCP spec against the live server; `scripts/e2e-live.sh` stands up `docker-compose.e2e.yml` and the CI job runs it. (10E) OpenTelemetry end to end — the Go API (ask stages, ingestion, `connector.sync`, `llm.generate`, and `db.<verb>` spans from a pgx tracer that sanitises SQL and never reads `Args`), the BFF's outbound headers, Tempo behind Grafana, `trace_id` on every log line; the first live run with an endpoint actually configured found that `Init` had never once executed — `resource.Merge` rejects two differing schema URLs, and the SDK's `resource.Default()` disagrees with the semconv version this package pins, so the API **exited on startup** in every environment that switched tracing on; fixed with a schemaless resource and a regression test that calls `Init` (mutation-checked — reverting the fix reproduces the exact `conflicting Schema URL` error); alert rules for the new sync and ask SLOs, each with a RUNBOOK section. The tracing claim then rests on what a traced live run actually produced, not on the spans being present in the source: the capture was decoded into span trees (`scripts/otlp-span-tree.py`), and one ask is **one** trace — `POST /api/v1/search/ask` at the root, `rag.ask` beneath it, and `rag.analyze` → `rag.retrieve` (with `db.WITH` and `db.SELECT`) → `rag.rank` → `rag.context` → `rag.generate` → `llm.generate` nested under that, alongside the `db.*` spans from the pgx tracer under the stage that issued them, the templated route on the HTTP span and `brainers.trace_id` on the access log. An upload in the same window produced `ingestion.pipeline`/`chunk`/`embed`/`enrich`. The BFF hop **does join**: 14 of the run's traces carry both `breno-web` and `company-brain-api`, a browser `GET /api/spaces` nesting down through the Next route to the API's own server span and its SQL. That measurement is worth recording because the first two reads of it were wrong — a protobuf-only decode of the capture stops dead at the first OTLP/JSON body (the Go exporter sends protobuf, the JS one JSON), which drops every BFF span and makes a joined trace look like two; and the access log carried no trace id at all, because `RequestLogger` logged through `Info` and `NewTraceHandler` reads the span out of the record's *context*, so the handler was correct, installed, and never fired for the one line an operator greps by hand — both are now fixed and pinned by tests. `connector.sync` and `workflow.*` were **not** observed: Nango is not in the e2e stack and no live flow triggers a workflow step. (10F/10G) `DELETE /knowledge/{id}/permanent` for an on-demand purge, plus the operational docs.

Items fixed in a phase are marked ✅ with the phase number below; the milestone acceptance criteria still govern whether a milestone is complete.

**Status legend:** ✅ Working (end to end via API *and* UI) · 🟡 Partial · ❌ Missing · 🐞 Bug that breaks the
promise (security or data loss).

## Milestone summary

Standing after phases 7–10. Read the blockers column, not the icon — several milestones are ✅ for their
features and still incomplete against their own acceptance table, and M10's criterion 6 ("M1–M9 acceptance
criteria met") is what actually governs the MVP.

| Milestone | Standing | Biggest blockers |
|---|---|---|
| M1 Knowledge Capture | 🟡 core paths work | no mobile share extension/intent; per-format live tests against real providers don't exist (fixtures only); JS-rendered links unsupported; bulk import only takes Markdown/text zips |
| M2 Knowledge Model | 🟡 storage solid, two edges missing | decisions can be read but not recorded from the UI; memory records and decisions are still a separate store from items; the Neo4j projection keeps the previous run's `SUPPORTED_BY` evidence edges after an item is re-processed |
| M3 Source Connections | 🟡 connect works, ingestion narrow | Confluence, SharePoint/OneDrive, Dropbox and HubSpot don't ingest; the 8 priority sources have no live end-to-end test (needs real accounts); development still falls back to plaintext credentials with a warning |
| M4 MCP / API Connectivity | 🟡 usable, unproven against the real clients | OAuth 2.1 + DCR is built but has never been exercised against live Claude.ai / ChatGPT, which needs a public https deployment; custom-scheme redirects (cursor://) aren't accepted; MCP Inspector has not been run |
| M5 Sync & Provenance | 🟡 provenance solid, deletion uneven | 8 providers have no deletion signal; Slack/Teams messages are per-sync digests; listings are capped per provider, so deletions aren't propagated past the cap (the run now says so in the job log instead of deleting on a partial listing) |
| M6 Search / Retrieval | 🟡 gate passes, faithfulness unmeasured | hit@3 83.3% and MRR 0.757 against floors of 80% / 0.65, but the faithfulness metric the criterion asks for (≥90%) is not implemented; reciprocal-rank fusion measures better and is deliberately not shipped because it breaks the refusal guard |
| M7 Portability / Export | ✅ P7 | — (scheduled workspace backups are listed as post-MVP; they are still not built) |
| M8 Permissions & Security | ✅ P10 | — |
| M9 1,000-Connection Readiness | 🟡 P9 | the full hourly 1,000-connection acceptance run **was executed on 2026-10-09 and FAILED its gate**: p95 schedule lag 327.66 s against a 300 s budget, and 500 jobs past the 2-minute job timeout. Throughput held — all 1,000 connections completed all four hourly syncs and no job was lost — so the failure is tail latency, not capacity. The run also called the fake provider **directly** rather than through a Nango proxy, and the host suspended for ~5 h mid-run, so the result needs a controlled re-run before it is trusted either way. Numbers: `docs/baselines/1000-connections.md` |
| M10 MVP Validation / Production Readiness | 🟡 | criterion 1 (fresh-checkout CI) is green on `cyndra-replica`, the work is merged into `main` (`ce0faf5`), and the first full pipeline run there showed 10 of 11 jobs green — the one red job is `Frontend E2E Smoke`, whose 24 mocked specs predate the 2026-10-02 restructure and fail 37 of 42; criterion 6 depends on M1–M9 above and is now blocked specifically by M9's failed acceptance run; criterion 3's drill covered Postgres and object storage but not Neo4j or Nango, no manifest has been applied to a real cluster, and the CI job that automates it completed a backup for the first time on 2026-10-10 (run `38024038822`) and has passed every run since |

---

## M1 — Knowledge Capture

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| File upload | ✅ P3 | PDF (text + scanned via OCR), DOCX, PPTX, XLSX, CSV, HTML, TXT, MD, PNG, JPG, WEBP, M4A/MP3/WAV/OGG (transcribed); any Unicode filename; 25 MB; limits shown in UI | scanned PDFs read embedded page images (no JBIG2/JPEG 2000, 30 pages max); audio/OCR run inside the upload request; per-format fixture tests exist, a live test per format against real providers does not | vision/transcription provider keys |
| Paste text / notes | ✅ P3 | "Add text" saves a Markdown note with any title; notes editable; duplicates reported | — | — |
| Links | ✅ P3 | SSRF guards, readability, YouTube, podcasts; PDF/Office/CSV/image/audio links extracted by type; unsupported types refused with 422 before queuing; URLs normalised; duplicates reported | no JS rendering; bulk import skips the pre-queue type check | — |
| Bulk import | 🟡 | Markdown/text zip (200 files), bookmarks | other formats via the same path as single upload | extractors |
| Voice / photo (web) | ✅ P3 | `/knowledge/capture` records voice (MediaRecorder) or reads a photo, lets you edit, saves into Knowledge | — | transcription/vision keys |
| Voice / photo (iOS, Android) | 🟡 P3 | records/describes and saves into Knowledge (text, links, voice transcript, photo description); duplicates reported | no share extension / share intent; no item detail screen | — |
| Meetings | ✅ P3 | `POST /meetings` + page; Zoom webhook routed by account to the linked workspace (Settings → Workspace), unlinked accounts refused; any title | not exercised against a live Zoom webhook | Zoom app |
| Email / WhatsApp | 🟡 | Gmail via Nango sync; WhatsApp text/links/audio | WhatsApp images/docs; optional forward-to-address | Nango, Meta app |
| Browser extension | ✅ P3 | snippet, URL and screenshot capture via `/browsing/capture`, scoped to the token's workspace | — | vision key for screenshots |
| Dedupe | ✅ P2 | per-workspace hash + URL lookup; duplicate flagged "Already in your knowledge"; failed duplicate reprocessed | URL normalisation (M1 links) | — |
| Failure & retry | ✅ P3/P10 | SKIP LOCKED claiming with leases, bounded worker pool, automatic retry with backoff, permanent failures with reasons, lease reaper, manual Retry that re-fetches links, real status + polling in UI; a re-run replaces the item's previous extraction instead of adding to it | cleanup failure is reported, not fatal, so a re-run whose delete fails can still double up — it is logged rather than silently ignored | — |
| Chunk + embed | ✅ P3 | chunk + embed before enrichment (searchable even if enrichment fails, flagged); stale chunks pruned on re-index | — | — |

**M1 acceptance criteria**
1. PDF (text and scanned), DOCX, PPTX, XLSX/CSV, TXT/MD, PNG/JPG/WEBP and M4A/MP3/WAV upload from the web with any Unicode filename up to 25 MB and reach `completed` with embeddings — one automated fixture test per format.
2. HTML article, PDF link, YouTube and podcast links produce readable text; unsupported links get a 422 before queuing.
3. Web, iOS, Android and the extension each capture text, link, photo and voice; every capture appears in the Knowledge list within 60 s.
4. Identical content in the same workspace returns the existing item, flagged as a duplicate; the same content in another workspace creates a new item (RLS on or off).
5. Failed items show a reason; Retry re-runs the full path; transient failures retry automatically with backoff; stuck jobs are reclaimed.
6. Items are searchable even when LLM enrichment fails.

## M2 — Knowledge Model

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Documents, evidence, chunks, embeddings | ✅ P4 | migrations 001/026/034/090; original filename, MIME, size and source type stored | — | — |
| Entities & relationships | ✅ P4/P10 | Postgres entities + Neo4j projection; review queue; purge removes them with the item; a re-run clears the item's previous extraction before writing the new one (mentions and edges in Postgres), with a test per failure mode — a failed or model-less enrichment keeps the previous extraction rather than wiping it | the Neo4j projection only merges: `MergeEvidenceRelationship()` keys `SUPPORTED_BY` on the Postgres entity id, so after a re-run the previous run's evidence edges stay on the Document node until the item is purged | LLM, Neo4j |
| Memory taxonomy | ✅ | migration 073, Memory page | — | — |
| Temporal memory (supersede) | ✅ P1 | `SupersedeRecord`; version history in Memory | — | — |
| Document versioning | ✅ P4 | note edits keep prior versions; view and restore (full re-index) | versions for non-note items (source updates are M5) | M5 |
| Decisions | 🟡 P1 | read in Memory → Decisions with source links | recording a decision from the UI | — |
| Tags / collections | ✅ P7 | tags, autotag, collections CRUD + UI; carried in the export bundle and restored by import, not re-derived | — | — |
| Knowledge spaces | ✅ P4 | spaces + members UI; move items into a space from the item page | — | — |
| Owner / author | ✅ P4 | owner on every create path (connector items: the connection's creator); shown in lists and the item page; "Only me" private items | mobile capture doesn't offer "Only me" yet | — |
| Sensitivity on items | ✅ P4 | set from the item page (owner or admin, only labels they're cleared for); enforced everywhere | — | — |
| Lifecycle | ✅ P4/P10 | rename, move to trash, Trash view, 30-day restore, scheduled purge of all derived data (legal hold respected), audit-logged; `DELETE /knowledge/{id}/permanent` purges one item on demand without waiting for the sweep | the purge scheduler only runs on the leader replica (`hygiene.StartScheduler` → `leader.DoIfLeader`); a non-leader skips it entirely, which is correct but means purge lags a failover | — |
| One item model | 🟡 P3 | mobile captures land in Knowledge | memory records and decisions still a separate store; decisions link back only via source refs | — |

**M2 acceptance criteria**
1. Every item shows owner, source type, original file metadata, created/updated time, space and sensitivity.
2. From the UI a user can rename, edit notes, tag, collect, move to a space and set sensitivity; each change is reflected in search and access control.
3. Delete → trash (gone from search, graph and memory recall); restore within 30 days; purge removes evidence, chunks, graph nodes and memory mirrors.
4. Editing creates a version; chunks are fully rebuilt with no stale tails.
5. Captures from every client land in the same Knowledge list.

## M3 — Source Connections

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Catalog | ✅ P5 | 1,035 providers; server-side search/filter/paging; "Ingests knowledge" badge and filter computed from implemented capabilities (test-enforced) | — | — |
| Nango connect / disconnect | ✅ P5 | connect, disconnect (keep or trash items), reconnect on the same connection | reconnect not yet exercised against a live Nango | OAuth app per provider in Nango |
| Nango ingestion | 🟡 | GitHub, Slack, Google Drive, Gmail, Notion, Linear, Jira | Confluence, SharePoint/OneDrive, Dropbox, HubSpot… (map to syncers or a generic Nango-sync path) | Nango sync scripts |
| Native connectors | ✅ P5 | 18 ingest (documents, issues or messages, as declared); Google Calendar connects only; undeclared kinds never dispatched | live end-to-end test per priority source against real accounts | provider accounts |
| Native OAuth | 🟡 | Microsoft, Salesforce (GitHub and Slack removed 2026-10-18; they connect through Nango, or a pasted token) | others need pasted tokens — route them through Nango instead | Nango |
| Credential storage | 🟡 P2 | AES-GCM; production refuses to boot without the key | development still falls back to plaintext with a warning; key rotation/re-seal | — |
| MCP servers as sources | ❌ | MCP gateway calls tools only | ingest MCP resources (post-MVP unless needed for 1,000) | — |

**M3 acceptance criteria**
1. Eight priority sources — Google Drive, Gmail, Slack, Notion, GitHub, Jira, Confluence, SharePoint/OneDrive — connect from the UI and produce searchable items within 15 minutes, each covered by a live end-to-end test.
2. The catalog shows an "Ingests knowledge" badge only for providers whose ingestion is implemented.
3. Expired connections show Reconnect, which keeps the same connection.
4. Production refuses to start without a credential encryption key.

## M4 — MCP / API Connectivity

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| External MCP endpoint | ✅ P6 | Streamable HTTP at `/mcp` and `/api/v1/mcp/external`: protocol 2025-06-18 (2025-03-26 / 2024-11-05 negotiated), signed `Mcp-Session-Id` (any replica; DELETE-ended sessions in Redis), JSON or SSE replies, batching per version, Origin allow-list, 401 + `WWW-Authenticate resource_metadata`, `isError` tool results; scripted client tests per scope | MCP Inspector run (not available offline) | — |
| OAuth for Claude.ai / ChatGPT connectors | ✅ P6 | OAuth 2.1 authorization server: protected-resource + AS metadata, dynamic client registration, PKCE S256, resource indicators, consent page with workspace picker and scope narrowing, rotating refresh tokens with reuse detection, revoke; "Apps you've authorized" on Connect AI | not yet exercised against live Claude.ai / ChatGPT (needs a public https API URL); custom-scheme redirects (cursor://) not accepted — Cursor/Claude Code use personal tokens | public https deployment |
| Token management UI | ✅ P6 | Connect AI: personal tokens (read/ask/export/write) with configs for Claude Code, Cursor, API; OAuth setup for Claude.ai/Desktop and ChatGPT; authorized apps with revoke | — | — |
| Token security | ✅ P2 | hashed, TTL, revocable; rejected after member removal, erasure, revocation or workspace deletion (tested live) | SCIM-disabled users' tokens are blocked but not revoked | — |
| Tools exposed | ✅ P6 | `search` (hybrid retrieval, no LLM, ChatGPT shape), `fetch` (paged full text + provenance), `list_documents` (filters, paging), `list_sources` (sync status), `ask_knowledge`, `export_knowledge`, `capture_note`/`capture_url` (`write` scope, owned by the token user, duplicates reported, viewers refused); documents as `breno://document/{id}` resources; simulated demo tools deleted; CLI `serve mcp` bridges stdio to the endpoint with a scoped token | — | — |
| Sensitivity over MCP | ✅ P2 | list/read/ask/export enforce spaces and labels, role grants resolved for tokens | — | — |
| REST API with tokens | ✅ P6/P8 | 15 public operations accept personal tokens with per-scope checks (read/ask/export/write); every other route refuses tokens; OAuth (MCP-audience) tokens refused on REST; per-token rate limits; write/export audit-logged; dead service-account path removed (migration 094); search results carry title, url and source | — | — |
| OpenAPI / SDKs | ✅ P6 | full schemas for the public API, bearerToken scheme with scopes, two-way router/spec drift test + schema/type test; Go and TS SDKs covering the public API with tests; docs/api/README.md | TS SDK doesn't auto-reconnect MCP sessions (CLI bridge does) | — |
| Outbound webhooks | ❌ | — | post-MVP | — |

**M4 acceptance criteria**
1. From Settings → Connect AI, a member creates a scoped token and copies a working config for Claude Desktop, Cursor and Claude Code (e2e test).
2. The endpoint passes MCP Inspector over Streamable HTTP; scripted initialize → tools/list → tools/call tests per scope.
3. Tools: search, fetch, ask, list_sources, capture (write scope), export — none return simulated data.
4. A confidential item is invisible over MCP and REST to a token without the grant (test).
5. A token is rejected within one request after member removal, erasure, revocation or workspace deletion (test).
6. OAuth 2.1 + DCR so Breno can be added as a Claude.ai / ChatGPT connector.
7. The same token works on the REST subset; OpenAPI has schemas for it; SDKs cover it.

## M5 — Sync & Provenance

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Scheduler | ✅ P5/P9 | durable Postgres queue (SKIP LOCKED + leases, resume from checkpoint), bounded worker pool on every replica, per-tenant/provider caps, round-robin fairness, timeouts, error backoff; a job also books a token against a per-(provider, org) and per-provider-global budget in Redis, so a busy provider defers rather than fails | the budget is a shared ceiling in Redis, not a hard client-side limiter — a Redis outage allows the call and logs it | — |
| Incremental cursors | ✅ P5/P9 | per-object checkpoints (Drive, Slack, Teams, Outlook); Drive moves to the Changes API cursor with `newStartPageToken`, which removes the `modifiedTime` page-boundary tie-loss | — | — |
| Backfill | ✅ P5 | continues across batches until done (10,000-item test); larger batches | full listings capped per provider — past the cap reconciliation is skipped and says so in the job log rather than silently deleting | — |
| Update propagation | ✅ P5 | upsert by (connection, external id); previous text kept as a version; re-indexed | items synced before migration 091 relinked only where safe | — |
| Delete propagation | ✅ P5/P9 | Drive, Notion, OneDrive, SharePoint, Outlook, Dropbox, Gmail, Jira, Confluence, GitHub, Zendesk → trash; partial listings never trash; connection removal keeps or trashes items; Slack `message_deleted`/`message_changed` apply to the single message they name; a truncated listing skips reconciliation loudly instead of reading absence as deletion | Slack, Teams, Linear, GitLab, Asana, ClickUp, HubSpot, Salesforce: no deletion signal yet; Teams messages stored as per-sync digests | — |
| Item provenance | ✅ P5 | connection, external id, source URL, author, source created/updated, synced time | — | — |
| Provenance in answers | ✅ P5 | every citation carries provider, link to original, author and last updated | — | — |
| Sync status to users | ✅ P5 | state incl. Partially failed with per-kind errors, activity drawer (jobs, logs, health), reconnect | — | — |
| Retries / rate limits | ✅ P5/P9 | permanent vs transient classification, Retry-After/429/503 deferral, ctx-aware backoff; per-provider requests-per-minute budgets read from the connector manifests, shared across replicas in Redis, holding a Lua script and a Go reference implementation to the same policy by test | a spent budget defers a job without counting an attempt, so a provider at its ceiling slows syncs rather than failing them | — |
| Webhooks | ✅ P5 | Slack (v0 signing) and GitHub (sha256) verified, mapped to the connection, sync queued in seconds (debounced) | webhook rate limit per IP may throttle very busy Slack workspaces | — |

**M5 acceptance criteria**
1. Every synced item stores connection, external id, source URL, author and source timestamp; every citation shows them.
2. An edit at the source supersedes the earlier version and a deletion removes it, within one sync interval (integration tests with a fake provider).
3. Backfill completes a 10,000-item fixture.
4. Permanent errors are not retried; Retry-After is honoured; partial failures surface in the UI with logs.
5. Slack and GitHub webhooks trigger a sync within 60 s.

## M6 — Search / Retrieval

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Semantic retrieval | ✅ | pgvector HNSW with space predicate; p95 86 ms at 10k docs | — | — |
| Keyword retrieval | ✅ P8 | generated `tsvector` column (migration 098) ranked by `ts_rank_cd`, normalised into the semantic arm's 0..1 range, with a `pg_trgm` fallback for identifiers full-text search cannot see (`INC-4471` is two lexemes) | the `websearch_to_tsquery` parse is OR-ed with the query's content words — a stopword-only query falls back to the trigram arm | — |
| Graph retrieval | ✅ P2 | Neo4j entity context filtered to readable documents | a shared entity's description/aliases may still come from a restricted doc; Cypher LIMIT applies before filtering | — |
| Hybrid ranking | ✅ P8 | fixed-weight fusion, top 15 (the shipped mode) | reciprocal-rank fusion is implemented, switchable and measured *better* on the golden set, but deliberately not shipped: it changes the scale the evidence-first refusal guard reads, so at its floor it answered 22 of 48 answerable questions against weights' 26. `Fusion.EvidenceFloor()` gives each mode a floor in its own units | — |
| Answers with citations | ✅ | ask + streaming ask, cited answer UI, conversation history; reopened threads rehydrate their citations from the stored document ids | — | — |
| Why this answer | ✅ | reasoning traces, `/trust/explain` | — | — |
| Sensitivity in answers | ✅ P2 | enforced in every arm, memory recall, library catalog and citations | — | — |
| Filters | ✅ P8 | space, source, type and date, applied **inside each arm's SQL** so top-K is computed after filtering, plumbed through `/search/query`, `/search/ask` and its stream, MCP `search`, the token REST API and both SDKs | — | — |
| Evals | ✅ P8 | 6 guard cases plus a 60-document seeded corpus and 55 questions through the real pipeline with a deterministic local embedder (no API key needed): hit@3 83.3%, MRR 0.757 against floors of 80% / 0.65, gated in CI; nightly against the real provider with the gate off. Numbers in `docs/baselines/retrieval-quality.md` | the faithfulness metric criterion 1 asks for (≥90%) is **not** implemented — the gate measures retrieval, not answer groundedness | — |

**M6 acceptance criteria**
1. Golden set ≥ 50 questions in CI: hit@3 ≥ 80%, MRR ≥ 0.65; faithfulness ≥ 90%.
2. Filters for space, source, type and date, each with an exclusion test.
3. Restricted or private-space items never reach any retrieval arm, answer or MCP result for a non-grantee (tests per arm).
4. Retrieval p95 ≤ 200 ms and ask p95 ≤ 10 s at 10k items, measured nightly.

## M7 — Portability / Export

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Workspace export (JSON / Markdown ZIP) | ✅ P7A | async `export_jobs` worker: a versioned v2 ZIP (`bundle.json` with tags/collections/space/owner/visibility/sensitivity/provenance, Markdown + front matter, original files, memory/decisions/graph JSONL, `checksums.sha256`) streamed to object storage; 7-day download window, lease reaper + expiry sweep, 3-running/10-a-day limits; `/knowledge/export` and `/knowledge/export/zip` re-implemented on the same writer with a 500-item cap; MCP `export_knowledge` inline for small sets, a job past the cap | — | — |
| Export permissions | ✅ P2 | exports contain only what the caller can read (the same predicate as retrieval, guarded by `TestReadSeamsApplyTheRule`); MCP and REST exports audit-logged | whole-workspace *jobs* are owner/admin only (403 for a member); job downloads audit-logged; a job that is not the caller's is a 404, never a 403 | — |
| Import | ✅ P7B | `POST /imports` (multipart upload or a prior-upload reference) with `format: auto\|breno\|obsidian\|notion`, auto-detected by what cannot be wrong — the bundle manifest, then Notion's page ids, then its CSVs, then a vault; an async `import_jobs` worker that restores metadata rather than re-deriving it (tags, collections, space, sensitivity, timestamps, owner by email, provenance) and de-duplicates on re-import; a per-item report of created/updated/skipped and warnings for a downgraded sensitivity or an unmapped owner; Breno ZIP, Obsidian/Markdown vault and Notion export all read; round trip A → B equal (counts, titles, tags, timestamps, files) and re-import adds nothing | — | — |
| Import cost | ✅ P7B | the estimated coin cost is shown and a large import confirmed before it is accepted, because ingestion is billed as pages | — | — |
| Download my data | ✅ P7A | `POST /me/data-export` — member-callable; a personal export job that adds `account.json` (profile, sign-in events, sessions, notifications) beside the caller's knowledge | — | — |
| Account deletion | ✅ P7C | `DELETE /me` with typed-email confirmation (+ an authenticator code when MFA is on), and `GET /me/deletion` previewing what it would do — the address to type, the workspaces, how much private content goes, and what blocks it; private items, versions and derived evidence purged through the Phase 4 item purge, workspace items kept with `created_by` NULL and shown as "Added by a former member", memberships ended, sessions, device tokens and OAuth grants revoked, the user row anonymised via `compliance.EraseUser`; a sole-owner guard (409) and legal hold both refuse; the whole thing in Settings → Security, and a receipt emailed | — | — |
| Workspace purge | ✅ P7C | `workspacesecurity.PurgeDeleted` no longer walks a hand-written list: migration 097 gives every one of the 88 tables carrying `org_id` an `ON DELETE CASCADE` foreign key to `organizations` (and fixes `users.active_org_id` to `SET NULL`), so `DELETE FROM organizations` reaches all of them — `TestEveryOrgTableCascades` fails by name if a table is ever added without one. Files go from object storage, nodes and edges from Neo4j (best effort, retried, leftovers recorded), Redis keys by prefix; a `deletion_receipts` row records the counts, the leftover probe included, and survives the org it describes | — | — |
| Backups | ❌ | — | scheduled exports (post-MVP) | — |

**M7 acceptance criteria**
1. A member exports their own knowledge and an admin the whole workspace as an async ZIP: `bundle.json` (versioned schema), Markdown with front matter, original files, memory, decisions, graph and a checksummed provenance manifest. Exports respect sensitivity and are audit-logged.
2. Round trip: export workspace A, import into empty workspace B → same item count, titles, tags, timestamps and files; re-import creates no duplicates.
3. Import a Breno ZIP, a Markdown/Obsidian vault and a Notion export.
4. Self-service "Download my data" and account/workspace deletion; purge leaves zero rows, files, vectors or graph nodes (tested).

## M8 — Permissions & Security

| Feature | Status | Working today | Remaining | Dependencies |
|---|---|---|---|---|
| Tenant isolation (RLS) | ✅ P10 | forced RLS keyed on `app.current_org` on **every** tenant-scoped table (023/032/043/076/078/081–084/087/090 then migration 100 for the remaining 43); production refuses to boot unless RLS is enforced with a non-superuser role; migration 088 clears the default app-role password; CI runs the whole suite a second time as `brainers_rls_test` (NOSUPERUSER NOBYPASSRLS) with `DB_RLS_ENFORCE=true` | 20 tables are deliberately exempt, each with a written reason and a two-way test: the global work queues a replica claims across workspaces (`sync_jobs`, `processing_jobs`, `import_jobs`, `export_jobs`, the outbox), pre-tenant lookups (`organization_members`, `mcp_access_tokens`, `oauth_grants`, webhook keyed tables) and `feature_flags` (a global flag is `org_id IS NULL`, which a policy keyed on the tenant would hide). `TestRLSCoversEveryTenantTable` enumerates `pg_class` and fails by name if a tenant table is neither covered nor exempt | — |
| Roles | ✅ | owner/admin/member/viewer + super admin; viewers read-only | — | — |
| Knowledge route permissions | ✅ P2/P4 | role + space checks on every document mutation, bulk actions, collections; managers-only hygiene, graph merges, discovery and source management (negative tests per role); every item has an owner, so a member can delete their own uploads | — |
| Sensitivity labels | ✅ P2/P4 | enforced on item pages and in search, answers, graph, memory recall, export, share, bulk actions and MCP; set from the item page by the owner or an admin, restricted to the labels the setter is cleared for (clearance endpoint) | — |
| Spaces | ✅ P2/P4 | enforced in every retrieval arm, graph, MCP, export and mutations; items are assigned to a space from the item page | — |
| Private memory | ✅ | visibility predicate | — | — |
| Credential encryption | 🐞 | AES-GCM | plaintext fallback; key rotation/re-seal | — |
| MFA, sessions | ✅ | TOTP, workspace-required MFA, revocation | — | — |
| Audit log | 🟡 | org, security, export/import, meetings | item create/delete/share/space change, search | — |
| Retention / legal hold | 🟡 | search history, agent tasks, routine runs | apply to knowledge items | M2 trash |
| Deletion purge | ✅ P7C | soft delete to trash, then `PurgeDeleted`: every org-scoped table reached by a cascading foreign key (migration 097), files removed from object storage, Neo4j nodes and edges purged, Redis keys by prefix, an append-only `deletion_receipts` row written and emailed, and any store that could not be reached recorded as a leftover rather than swallowed. A purge integration test seeds every org-scoped table and asserts zero rows, no files and nothing left in the graph; `TestEveryOrgTableCascades`, `TestAccountSweepCoversEveryUserReference` and `TestStorageColumnsAreKnown` keep the schema honest | — | — |

**M8 acceptance criteria**
1. Production refuses to boot unless RLS is enforced, the DB role is not a superuser and the encryption key is set.
2. Every table with `org_id` has forced RLS (a test inspects `pg_class`).
3. Every knowledge mutation checks role and space write access, with a negative test per role.
4. Search, answers, graph, memory recall, export, share, import and MCP respect spaces and labels (tests).
5. Item create/delete/share/space change and export are audit-logged.
6. Purge leaves no trace in Postgres, Neo4j or object storage (tested); no hardcoded secrets.

## M9 — 1,000-Connection Readiness

| Area | Status | Remaining |
|---|---|---|
| Scheduler throughput | ✅ P5 | durable queue + bounded worker pools on every replica |
| Tenant fairness | ✅ P5 | per-tenant caps + round-robin claiming (tested) |
| Indexes / retention | ✅ P5 | claim/lease/history indexes; sync logs 30 days, finished jobs 90 days |
| Nango | ✅ P9 | paginated listing, bounded concurrent reconcile; two replicas behind `nango-service` with a rolling strategy, readiness on `/ready`, a PodDisruptionBudget and raised CPU requests; `POST /api/v1/integrations/nango/webhook` records a connection the moment authorization finishes and queues its first sync, with the (provider-config-key, connection-id) → workspace route written in the same statement that creates the connector, so the reconcile sweep drops to hourly as a backstop; both of Nango's signature schemes accepted, every delivery refused when no key is configured | neither replica has been run against a real Nango instance — see `docs/operations/NANGO_SCALING.md` for exactly what was and was not verified | — |
| Observability | ✅ P5/P9 | queue depth, schedule lag, duration, failures, items, workers, reaped leases + Grafana panels; alert rules for sync failure rate, lease churn, schedule lag and queue depth, each with a RUNBOOK section | the alert `for:` windows and thresholds are reasoned, not tuned against production traffic | — |
| Catalog / UI scale | ✅ P5 | server-side search and pagination | — | — |
| Load test | 🟡 P9 | `apps/api/cmd/loadtest` seeds the 1,000-connection shape (50 workspaces, one with 500) and runs N replicas of the **real** scheduler and worker pool over the real Postgres queue against a fake provider that injects 429s and 502s, with a simulated rolling restart and a `-gate` exit code; nightly-eval.yml runs a reduced 100-connection job so a scheduling or fairness regression fails the build | the fake provider is called **directly**, not through a Nango proxy — Nango refuses loopback and private base URLs, so the proxy hop is the one part of the criterion the harness cannot exercise; DB CPU is sampled from `docker stats`, not `pg_stat_statements`; **the full 1,000-connection run was executed on 2026-10-09 and failed its gate** — see the result below | — |

**M9 acceptance criteria** — load test: 1,000 connections across 50 workspaces (one with 500, 49 with ~10), hourly
policy, fake provider behind Nango proxy. Pass if p95 schedule lag < 5 min, no sync exceeds its timeout,
goroutines and memory stay under 2× baseline, zero lost jobs across a rolling restart, small-workspace lag
unaffected by the large one, DB CPU < 60%. Dashboards show lag, duration, failures and queue depth.

**Result (2026-10-09) — executed, and FAILED.** Every gated criterion was
exercised on one dev host against a throwaway database:

| Criterion | Result |
|---|---|
| p95 schedule lag < 5 min | **327.657 s — fail** |
| No sync exceeds its timeout | **500 jobs past the 2-minute timeout — fail** |
| Zero lost jobs across a rolling restart | 0 stuck on a lapsed lease, `min_completed_jobs_per_connection` 4 — pass |
| Small-workspace lag unaffected by the large one | 317.634 s ≤ 350.895 s — pass |
| Goroutines and memory < 2× baseline | goroutines 126 vs 76 steady — pass; container memory 162.2 MiB peak, no same-unit baseline to judge against |
| DB CPU < 60% | median 3.98%, p95 28.05%, **peak 129.65%** — fails at the peak |
| Fake provider behind a Nango proxy | **not exercised** — the run omitted `-base` and called the fake directly |

Throughput is not what failed: all 4,000 scheduled jobs (1,000 connections ×
4 hourly cycles) completed, 160,000 items were ingested, and the fairness split
held. The p95 lag is a *tail* problem — job duration was 0.413 s at p50 against
169.867 s at p95. The run is also not a controlled measurement: the host
suspended for roughly five hours mid-run (a 3-hour run occupied 8 h 11 m of wall
clock), and the harness deleted its own rows on exit, so the tail could not be
investigated afterwards. Full numbers and caveats:
`docs/baselines/1000-connections.md`.

## M10 — MVP Validation / Production Readiness

| Area | Status | Remaining |
|---|---|---|
| Go tests | ✅ P10 | 105 packages pass on a fresh database, and the whole suite is run a second time in CI as a non-superuser (`brainers_rls_test`, NOSUPERUSER NOBYPASSRLS, `DB_RLS_ENFORCE=true`) — that second run is what makes the RLS policies load-bearing rather than decorative |
| CI | ✅ P10 | `gofmt` green; `tsconfig.json` no longer picks up the generated `.next-e2e` types; the RLS-role run added; a new `e2e-live` job runs the unmocked suite. **Merged 2026-10-10** (`ce0faf5`, a real merge — `main` had moved on independently with the owner's landing merge, `2d98daa`). Running the whole pipeline against `main` for the first time found four defects that no local run could see, three of them now fixed: a data race in a test double in `internal/integrations` (invisible because `go.sh` defaults `CGO_ENABLED=0` and the race detector needs cgo), two `quay.io/minio/*` tags that had ceased to exist, and an `npm` flag that made the live suite's browser uninstallable. The `backup-images` job needed two more fixes of its own — `5b79a87` — and **is green on `main` on every run since `38024038822`** (`ce0faf5`, `ef2f2bd`, `2d53238`), the first runs in which that job has ever completed a backup. **`Frontend E2E Smoke` is still red**, and honestly: see Web e2e |
| Web e2e | ✅ P10 | a real-backend suite under `apps/web/e2e-live` (Playwright, `playwright.live.config.ts`): sign up through the real form, upload, wait for ingestion, retrieve, open the cited source, export a real ZIP, delete the account and prove the login stops working, plus an MCP spec against the live server. `scripts/e2e-live.sh` brings up `docker-compose.e2e.yml` (API + Postgres + Neo4j + Redis + MinIO + a real Next.js build) and runs it; `docs/runbooks/e2e-live.md` says how, and the CI job now passes (`Live E2E (real API + DB)` green on `ce0faf5`'s predecessor). **The 24 mocked spec files in `apps/web/e2e/` do not cover what this row used to claim.** 37 of their 42 tests fail — measured on `main` itself, run `38020659908` at `c3e9211`: `37 failed / 5 passed / 1 skipped (23.2m)`, and reproduced on every run since (`ce0faf5`: `37 failed / 5 passed`, 23.1m). They drive the routes and assert the copy the product had before the 2026-10-02 restructure (`/dashboard` → `/knowledge`, `/search` → `/chat`, `/admin/usage` → `/analytics`, and agents/routines/approvals/actions/skills/teach/artifacts/brands/admin-console hidden behind a redirect). They had never run in CI, because the job's `npm ci` needs `apps/web/package-lock.json`, which was missing from `main` until `52c45ca` restored it; the 2026-10-08 run (`37833467926`) shows the job failing in 19 s with no test executed. Restoring the lockfile is what finally ran them. Rewriting 24 spec files against the current UI is a product decision, not a CI fix, and is left to the owner |
| Backups | ✅ P10 | `infra/k8s/cronjob-backup.yaml` and the image job dump via `pg_dump` as a `BYPASSRLS` backup role rather than as `brainers_app` into an emptyDir, so forced-RLS tables are dumped in full; the dump is age-encrypted and shipped to object storage with retention, and `cronjob-backup-verify.yaml` reads the object back, decrypts it and restores it into a scratch database, comparing row counts. **The Postgres half of the drill was executed for real** against a local S3-compatible server — five counts matched and three failure paths (empty bucket, wrong age identity, a truncated dump) were confirmed to fail rather than pass quietly; `docs/runbooks/restore.md` records it and says what it does not cover | the Nango and Neo4j restores were **not** executed, no real object-storage provider (R2/S3) was used, there is no `pg_basebackup`/WAL archiving (RPO is the hourly dump), and the manifests have never been applied to a cluster — no cluster was available |
| Migrations | ✅ P10 | `cmd/migrate` runs them as a separate step behind `pg_advisory_lock(0x6272656e6f)`; `infra/k8s` runs it as an init/job with the DDL role, so the app role no longer needs DDL; `MIGRATE_ON_START` defaults true only in development, and the API refuses to serve against a schema behind the binary (`ErrSchemaBehind` / `PendingMigrations`) | — |
| Observability | ✅ P10 | OpenTelemetry traces end to end: the Go API (`middleware/tracing.go`, `rag.ask`/`analyze`/`retrieve`/`rank`/`context`/`generate`, ingestion, `connector.sync`, `llm.generate`, and `db.<verb>` spans from a pgx QueryTracer that sanitises SQL and never reads `Args`), the BFF (`instrumentation.node.ts` + `outboundTraceHeaders()` in the one shared proxy `lib/server/backend.ts` that every BFF route calls), Tempo as the store, Grafana wired to it, and `trace_id` on the log lines; Prometheus/Grafana cover answers. Measured on a traced live run, not asserted: the ask pipeline is one nested trace, and 14 traces carry both services, so the browser → BFF → API hop does join | `connector.sync` and `workflow.*` appear in no trace the e2e stack can produce (no Nango, no workflow trigger); the run had no provider credential, so the model call fails inside `rag.generate` rather than returning an answer |
| Release | ✅ | Trivy, SBOM, cosign |

**M10 acceptance criteria**
1. CI green on a fresh checkout. — **not met, and closer than it was.** `cyndra-replica` is green, and the work is now merged into `main` (`ce0faf5`). The first run of the whole pipeline against `main` (`38020659908` at `c3e9211`) showed 10 of 11 jobs green and one red: `Frontend E2E Smoke`, which fails 37 of its 42 tests against the pre-2026-10-02 information architecture — tests that had never run in CI at all, because the missing `apps/web/package-lock.json` killed the job at `npm ci` in 19 s. Four other defects that same run exposed are fixed and re-verified here, and the one other red job, `Backup Images + Restore Verification`, is green on `main` on every run since (`38024038822`, `ef2f2bd`, `2d53238`). The criterion stays unmet until the smoke suite is dealt with, which is an owner decision.
2. At least one unmocked end-to-end flow (upload → ask with citation → export) in CI. — met by `apps/web/e2e-live` and the `e2e-live` job. The answer step is skipped unless a provider credential is in the environment; `E2E_REQUIRE_MODEL=1` (which the CI job sets whenever `QWEN_API_KEY` exists) turns that skip into a failure rather than a silent pass.
3. Backups land in object storage; a restore drill is documented and passes. — met for the database: the dump is age-encrypted into object storage and a verify job restores it into a scratch database and compares counts, and the drill was executed for real against a local S3-compatible server with three failure paths confirmed to fail. **The CI job that automates it had never once completed a backup**, which only became visible on 2026-10-10 when the dead MinIO image was replaced and the job stopped failing at "Initialize containers": the command in front of `backup-postgres.sh` ran `rclone mkdir` before the script that defines the remote, so it died with "didn't find section in config file", and the seed inserted a document with no evidence row, so the verification's documents-to-evidence assertion could only ever fail. Both are fixed — reproduced end to end here against a real Postgres and MinIO, ending `PASS`, and then **`Backup Images + Restore Verification` went green on GitHub's runners for the first time** (run `38024038822` on `main` at `ce0faf5`, 2026-10-10) **and has stayed green on every run since**. The Neo4j and Nango restores were not executed and nothing was applied to a real cluster.
4. Migrations run as a separate privileged job with a lock. — met.
5. Traces cover the ask pipeline end to end. — met, and measured rather than asserted. A traced live run was decoded into span trees: one ask is one trace, `POST /api/v1/search/ask` at the root with `rag.ask` under it and `rag.analyze` → `rag.retrieve` → `rag.rank` → `rag.context` → `rag.generate` → `llm.generate` nested beneath, the `db.<verb>` spans under the stage that issued them, an upload producing `ingestion.pipeline`/`chunk`/`embed`/`enrich`, and the `trace_id` on the access-log line equal to the trace it belongs to. The browser-to-API hop joins: 14 traces in that run carry both `breno-web` and `company-brain-api`, a `GET /api/spaces` nesting from the browser's request through the Next route to the API's server span and its SQL. Two measurement traps are recorded in `docs/runbooks/e2e-live.md` because both produced a wrong answer first — a protobuf-only decode silently drops every BFF span at the first OTLP/JSON body, and the access log carried no trace id because it logged through `Info` instead of `InfoContext`. Not covered: `connector.sync` and `workflow.*`, which this stack cannot produce.
6. M1–M9 acceptance criteria met. — **not** met; see the milestone summary. The binding blocker is now M9: its acceptance run was executed on 2026-10-09 and failed (p95 lag 327.66 s against a 300 s budget, 500 jobs past the job timeout), so M10 cannot be closed even though 1–5 are met.

---

## Implementation phases

Ordered so the product stops leaking or losing data first, then becomes complete.

| Phase | Goal | Milestones advanced |
|---|---|---|
| **1. Focus** | Hide non-MVP surfaces; knowledge-first navigation in the Cyndra layout; "Your knowledge stays with you" positioning; fix dead links (Team/Audit/Analytics) and the unreachable Connect-AI/token screen; CI green (gofmt, stale types) | M4, M10 |
| **2. Stop the leaks** | Sensitivity + spaces in every retrieval arm, graph, memory recall, MCP ask/export and export; tokens die with membership; hash dedupe scoped to workspace; RBAC + space checks on knowledge mutations (delete first); export permission; production fail-fast (RLS, DB role, encryption key) | M4, M6, M7, M8 |
| **3. Reliable capture** | Filename fix; retry/re-fetch; auto-retry + reaper + job claiming; embeddings independent of enrichment; correct status polling; web voice/photo capture page; PPTX/XLSX/CSV/audio extractors; PDF links; extension screenshot | M1 |
| **4. Complete knowledge model** | Owner column; sensitivity setter; move to space; rename; trash/restore/purge; document versions; mobile captures into Knowledge; decisions UI | M2 |
| **5. Provenance & sync** | Provenance fields end to end; durable sync queue; update/delete propagation; backfill; engine correctness; reconnect; "Ingests knowledge" badges; priority-source coverage | M3, M5 |
| **6. MCP & API** | Real search/fetch/capture tools; remove simulated tools; Streamable HTTP; OAuth 2.1 + DCR; token REST subset; OpenAPI schemas; SDKs | M4 |
| **7. Portability** | Full-fidelity async export; self-service export and deletion; complete purge; round-trip import; Notion import | M7, M8 |
| **8. Retrieval quality** | Filters; full-text keyword arm; golden set + faithfulness in CI | M6 |
| **9. Scale** | Indexes/retention; sync metrics; Nango HA; 1,000-connection load test | M9 |
| **10. Production readiness** | RLS on all tenant tables; real-backend e2e; backups + restore drill; migration job; tracing | M8, M10 |

## UI structure (Cyndra layout, MVP content)

Sidebar, in order:
- **New Chat** + chat history — *ask your knowledge*, answers with citations and provenance.
- **Knowledge** — every item; *Add to knowledge*: upload, link, text, voice, photo, meeting, import.
- **Sources** — the Cyndra Integrations layout (Browse · Connected · MCP servers), with "Ingests knowledge" badges and sync status.
- **Memory** — memory, timeline, decisions, graph, review.
- **Connect AI** — use your knowledge in Claude, ChatGPT, Cursor: tokens, copy-paste configs, API.
- **Export** — export, import, download my data.
- **More** — Team, Spaces, Permissions (labels), Provenance, Audit, Usage, Billing, Settings.

Hidden routes redirect to `/knowledge`. The mobile apps' Approvals tab and the approvals/commitments cards on
their Home screens are hidden in Phase 3, together with routing mobile captures into Knowledge, so both native
apps are rebuilt and re-tested once.
