# Breno MVP — Knowledge Preservation & Portability

**Promise:** *Your knowledge stays with you.*
**Audit date:** 2026-10-06, branch `cyndra-replica` (after the Cyndra UI replica work). Every status below was
verified by reading the code path (handler → service → repository → web page/BFF), not from docs.
Backend checks at audit time: `go build` / `go vet` clean, 93 Go test packages pass on a fresh DB with all
87 migrations; web source type-checks; `gofmt` reports 39 unformatted files (CI format step is red).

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

Items fixed in a phase are marked ✅ with the phase number below; the milestone acceptance criteria still govern whether a milestone is complete.

**Status legend:** ✅ Working (end to end via API *and* UI) · 🟡 Partial · ❌ Missing · 🐞 Bug that breaks the
promise (security or data loss).

## Milestone summary

No milestone meets its acceptance criteria today. Honest standing:

| Milestone | Standing | Biggest blockers |
|---|---|---|
| M1 Knowledge Capture | 🟡 core paths work, many broken edges | filename validator rejects common names; retry never re-fetches; web voice/photo page 404; items unsearchable when LLM extraction fails; cross-tenant dedupe leak |
| M2 Knowledge Model | 🟡 storage solid, lifecycle missing | no owner column; no sensitivity setter; no space assignment UI; no delete/trash/restore/rename; no document versioning; mobile captures land in a separate store |
| M3 Source Connections | 🟡 connect works, ingestion narrow | 1,035 apps can *connect*, only 7 Nango + ~12 native providers *ingest*; several "implemented" connectors ingest nothing |
| M4 MCP / API Connectivity | 🟡 usable by Cursor/Claude Code only | no reachable UI to create a token (redirect loop); tokens outlive membership; no real search/capture tools; CLI path serves simulated data; no OAuth; no token-auth REST |
| M5 Sync & Provenance | 🟡 / ❌ | items don't record connection, URL, author or source time; edits create duplicates; deletes never propagate; no backfill; webhooks are stubs |
| M6 Search / Retrieval | 🟡 answers with citations work | sensitivity labels and graph context leak restricted content; no filters; keyword arm is a single ILIKE; evals tiny and not in CI |
| M7 Portability / Export | ✅ P7 | only scheduled workspace backups, which the inventory lists as post-MVP |
| M8 Permissions & Security | 🟡 roles + MFA work, isolation does not | RLS off by default and absent on 59 tenant tables; any member can delete any document; credentials stored in plaintext if the key is unset |
| M9 1,000-Connection Readiness | ❌ | no job queue or worker pool, no backfill, no sync metrics, no load test |
| M10 MVP Validation / Production Readiness | 🟡 | CI red (gofmt); 23/24 e2e specs mocked; backups write to a temp volume; migrations race on startup |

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
| Failure & retry | ✅ P3 | SKIP LOCKED claiming with leases, bounded worker pool, automatic retry with backoff, permanent failures with reasons, lease reaper, manual Retry that re-fetches links, real status + polling in UI | entities/relationships accumulate across re-runs (non-cascading FKs from migration 038) | — |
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
| Entities & relationships | ✅* P4 | Postgres entities + Neo4j projection; review queue; purge removes them with the item | entities accumulate across pipeline re-runs of the same item | LLM, Neo4j |
| Memory taxonomy | ✅ | migration 073, Memory page | — | — |
| Temporal memory (supersede) | ✅ P1 | `SupersedeRecord`; version history in Memory | — | — |
| Document versioning | ✅ P4 | note edits keep prior versions; view and restore (full re-index) | versions for non-note items (source updates are M5) | M5 |
| Decisions | 🟡 P1 | read in Memory → Decisions with source links | recording a decision from the UI | — |
| Tags / collections | ✅ | tags, autotag, collections CRUD + UI | include in export | M7 |
| Knowledge spaces | ✅ P4 | spaces + members UI; move items into a space from the item page | — | — |
| Owner / author | ✅ P4 | owner on every create path (connector items: the connection's creator); shown in lists and the item page; "Only me" private items | mobile capture doesn't offer "Only me" yet | — |
| Sensitivity on items | ✅ P4 | set from the item page (owner or admin, only labels they're cleared for); enforced everywhere | — | — |
| Lifecycle | ✅ P4 | rename, move to trash, Trash view, 30-day restore, scheduled purge of all derived data (legal hold respected), audit-logged | no "delete permanently now"; purge scheduler not leader-gated (a second instance skips safely) | — |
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
| Native OAuth | 🟡 | GitHub, Slack, Microsoft, Salesforce | others need pasted tokens — route them through Nango instead | Nango |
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
| REST API with tokens | ✅ P6 | 15 public operations accept personal tokens with per-scope checks (read/ask/export/write); every other route refuses tokens; OAuth (MCP-audience) tokens refused on REST; per-token rate limits; write/export audit-logged; dead service-account path removed (migration 094) | search results carry no document title (fetch it, or use MCP `search`) | — |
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
| Scheduler | ✅ P5 | durable Postgres queue (SKIP LOCKED + leases, resume from checkpoint), bounded worker pool on every replica, per-tenant/provider caps, round-robin fairness, timeouts, error backoff | caps are concurrency limits, not per-minute rate budgets | — |
| Incremental cursors | 🟡 | per-object checkpoints (Drive, Slack, Teams, Outlook) | fix Drive tie-loss at page boundaries | — |
| Backfill | ✅ P5 | continues across batches until done (10,000-item test); larger batches | full listings capped per provider (deletions not propagated beyond the cap) | — |
| Update propagation | ✅ P5 | upsert by (connection, external id); previous text kept as a version; re-indexed | items synced before migration 091 relinked only where safe | — |
| Delete propagation | ✅ P5 | Drive, Notion, OneDrive, SharePoint, Outlook, Dropbox, Gmail, Jira, Confluence, GitHub, Zendesk → trash; partial listings never trash; connection removal keeps or trashes items | Slack, Teams, Linear, GitLab, Asana, ClickUp, HubSpot, Salesforce: no deletion signal yet; Slack/Teams messages stored as per-sync digests | — |
| Item provenance | ✅ P5 | connection, external id, source URL, author, source created/updated, synced time | — | — |
| Provenance in answers | ✅ P5 | every citation carries provider, link to original, author and last updated | — | — |
| Sync status to users | ✅ P5 | state incl. Partially failed with per-kind errors, activity drawer (jobs, logs, health), reconnect | — | — |
| Retries / rate limits | ✅ P5 | permanent vs transient classification, Retry-After/429/503 deferral, ctx-aware backoff | per-provider requests-per-minute budgets | — |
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
| Keyword retrieval | 🟡 | one `ILIKE` on the whole query | `tsvector` + `ts_rank` | migration |
| Graph retrieval | ✅ P2 | Neo4j entity context filtered to readable documents | a shared entity's description/aliases may still come from a restricted doc; Cypher LIMIT applies before filtering | — |
| Hybrid ranking | ✅ | fixed-weight fusion, top 15 | consider reciprocal-rank fusion after evals exist | evals |
| Answers with citations | ✅ | ask + streaming ask, cited answer UI, conversation history | — | — |
| Why this answer | ✅ | reasoning traces, `/trust/explain` | — | — |
| Sensitivity in answers | ✅ P2 | enforced in every arm, memory recall, library catalog and citations | — | — |
| Filters | ❌ | — | space, source, type, date | — |
| Evals | 🟡 | 6 guard cases; 9-question baseline (hit@3 66%) run by hand | ≥50-question golden set + faithfulness metric in CI | seeded corpus |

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
| Tenant isolation (RLS) | 🟡 P2 | policies on 29 tables; production refuses to boot unless RLS is enforced with a non-superuser role; migration 088 clears the default app-role password | 59 tenant tables still without RLS (Phase 10) | — |
| Roles | ✅ | owner/admin/member/viewer + super admin; viewers read-only | — | — |
| Knowledge route permissions | ✅ P2 | role + space checks on every document mutation, bulk actions, collections; managers-only hygiene, graph merges, discovery and source management (negative tests per role) | members can't delete their own uploads outside a space until items have an owner (M2) | M2 |
| Sensitivity labels | ✅ P2 | enforced on item pages and in search, answers, graph, memory recall, export, share, bulk actions and MCP | no way to set a label on an item yet (M2) | M2 |
| Spaces | ✅ P2 | enforced in every retrieval arm, graph, MCP, export and mutations | assigning items to spaces from the UI (M2) | M2 |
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
| Nango | 🟡 P5 | paginated listing, bounded concurrent reconcile; HA deployment and auth webhooks remain |
| Observability | ✅ P5 | queue depth, schedule lag, duration, failures, items, workers, reaped leases + Grafana panels |
| Catalog / UI scale | ✅ P5 | server-side search and pagination |
| Load test | 🟡 P5 | harness in `apps/api/cmd/loadtest` (fake provider, replicas, restarts); small-scale and compressed 1,000-connection runs done; full hourly 1,000-connection acceptance run through Nango + DB CPU measurement remain |

**M9 acceptance criteria** — load test: 1,000 connections across 50 workspaces (one with 500, 49 with ~10), hourly
policy, fake provider behind Nango proxy. Pass if p95 schedule lag < 5 min, no sync exceeds its timeout,
goroutines and memory stay under 2× baseline, zero lost jobs across a rolling restart, small-workspace lag
unaffected by the large one, DB CPU < 60%. Dashboards show lag, duration, failures and queue depth.

## M10 — MVP Validation / Production Readiness

| Area | Status | Remaining |
|---|---|---|
| Go tests | ✅ | — |
| CI | 🐞 | gofmt (39 files); stale `.next-e2e` types included by `tsconfig.json`; tests run as superuser |
| Web e2e | 🟡 | 23 of 24 specs mocked — add a real-backend flow: upload → ask with citation → export |
| Backups | 🐞 | dumps go to a temporary volume and fail on forced-RLS tables; no Neo4j backup or restore drill |
| Migrations | 🟡 | run on every API start with no lock; app role can't run DDL in k8s — move to a privileged job with an advisory lock |
| Observability | 🟡 | Prometheus/Grafana for answers; OpenTelemetry traces not started |
| Release | ✅ | Trivy, SBOM, cosign |

**M10 acceptance criteria**
1. CI green on a fresh checkout.
2. At least one unmocked end-to-end flow (upload → ask with citation → export) in CI.
3. Backups land in object storage; a restore drill is documented and passes.
4. Migrations run as a separate privileged job with a lock.
5. Traces cover the ask pipeline end to end.
6. M1–M9 acceptance criteria met.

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
