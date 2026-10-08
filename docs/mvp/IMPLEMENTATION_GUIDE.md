# Implementation guide — remaining MVP phases (7–10)

Companion to `HANDOFF.md` (read it first) and `docs/mvp/feature-inventory-and-milestones.md` (the plan of
record: status, acceptance criteria, progress log). This guide says **how** to build what remains, phase by
phase, grounded in the code as it stands at commit `40bc252` on `cyndra-replica`.

Order: **Phase 7 → 8 → 9 → 10.** Phase 7 completes the product promise ("Your knowledge stays with you");
8 makes it pleasant; 9 proves the 1,000-connection target; 10 makes it safe to run in production. Some
Phase 10 items (RLS coverage, CI as non-superuser) can start in parallel with 7 if you have capacity — they
touch different code.

---

## How to work (applies to every phase)

1. **Before coding a phase:** re-read its rows and acceptance criteria in the inventory doc, then read the
   code paths named below end to end. Confirm the gap still exists (things move); if something here is
   already done, say so and skip it.
2. **Split into workstreams with disjoint files** (each phase below lists them). If you use parallel
   subagents, give each a self-contained brief that names the files it owns and the files it must not touch,
   and tell them not to commit. Subagents frequently stop on usage rate limits — resume them with a
   "continue where you left off; your edits are in the working tree" message.
3. **Non-negotiables** (see `HANDOFF.md` §5): shared read rule on every read path, write rule on every
   mutation, no fake functionality, DESIGN.md tokens only (status by icon + label), hidden features stay
   hidden, OpenAPI copies byte-identical, never read `.env`/`keys.md`, never touch `apps/mobile`.
4. **Migrations:** next free number is `095`. One migration per workstream; check the highest number
   right before you create one (parallel agents collide). Migrations run at API startup
   (`internal/infrastructure/database/postgres/migrations.go`), so they must be safe on existing data and
   re-runnable where reasonable (`IF NOT EXISTS`, guarded backfills).
5. **Verification before every commit** (`HANDOFF.md` §7): build/vet/gofmt; full `go test ./...` on a
   fresh throwaway DB **twice**; mutation-check every security/correctness rule you add (remove it → its
   test must fail → restore); `npx tsc --noEmit` + `npm run build` + stock-color sweep for web; SDK/CLI/
   mobile tests if touched; a live run of the new flow against a locally started API (spare port, e.g.
   8094, against `company_brain_dev`) — clean up what you create.
6. **Close the phase:** update the inventory doc (progress-log entry + each row's status/remaining text —
   honest, with what wasn't verified), commit `Phase N: …` with a body listing what changed, push to
   `cyndra-replica`, update `HANDOFF.md` §4/§8/§9 if they changed.

---

## Phase 7 — Portability (M7, with M8 deletion items)

**Goal:** a user can take *all* of their knowledge out in open formats, bring knowledge in from other
tools, round-trip without loss, and leave completely — all self-service.

**Acceptance (from the inventory):** async ZIP export (versioned `bundle.json`, Markdown with front
matter, original files, memory, decisions, graph, checksummed provenance manifest); respects the read rule;
audit-logged; round trip A → B equal (counts, titles, tags, timestamps, files) with no duplicates on
re-import; import Breno ZIP + Obsidian/Markdown vault + Notion export; self-service "Download my data"
including knowledge; self-service account + workspace deletion; purge leaves zero rows/files/vectors/graph
nodes (tested).

**Current state:** `internal/application/portability/service.go` — `Export(ctx, caller, docIDs)` returns a
`Bundle{bundle_version, exported_at, source{org_id}, documents[]}` built in memory, **lossy** (content
rebuilt from evidence spans, no original files, no tags/collections/space/owner/visibility/provenance, no
memory/decisions/graph); `ExportZip` writes Obsidian-style Markdown + `manifest.json` with filename
collision risk; `Import` / `ingestDocs` re-ingest each doc as `.md` dropping metadata. HTTP handlers in
`internal/interfaces/http/portability_handler*.go`; web page `apps/web/app/(dashboard)/export/page.tsx`
(BFF routes under `apps/web/app/api/knowledge/export*` and `/import`). `internal/compliance/dsr.go`
`ExportUser` (admin-gated, profile/auth events/sessions/notifications only, no knowledge) and `EraseUser`
(anonymises the user row, deletes sessions/notifications; **does not** touch the user's items, memory,
blobs, tokens beyond Phase 2's revocation, or membership). `internal/workspacesecurity/service.go`
`ScheduleDeletion` / `RestoreWorkspace` / `PurgeDeleted` (does `DELETE FROM organizations` with a
soft-delete fallback; the non-cascading `users.active_org_id` FK makes it fall back; ~44 org tables have no
FK so rows orphan; Neo4j and object storage are not purged). Item-level purge (Phase 4) lives in the
lifecycle service and already removes ~20 tables + files + graph for one document — **reuse it**.

### Workstream 7A — Export v2 (do first; 7B depends on its format)

**Format — define it in code and in `docs/api/export-format.md` before building:**

```
breno-export-<workspace-slug>-<yyyymmdd-hhmm>.zip
├── bundle.json                 # manifest + all structured data (schema below)
├── markdown/<slug>--<id8>.md   # one file per item; front matter + body text
├── files/<id>/<original_filename>   # original uploads (byte-exact), when stored
├── memory/records.jsonl        # memory records the caller can see (incl. version history)
├── decisions/decisions.jsonl
├── graph/entities.jsonl, graph/relationships.jsonl   # only entities/edges backed by exported items
└── checksums.sha256            # sha256 of every file above (bundle.json lists them too)
```

`bundle.json` (`schema: "breno.export/v2"`, keep v1 import support):
`{schema, exported_at, exported_by{id,name,email}, scope: "personal"|"workspace", workspace{id,name},
items:[{id, title, source_type, original_filename, mime_type, size_bytes, created_at, updated_at,
created_by{id,name}, visibility, sensitivity, space{id,name}, tags[], collections[], provenance{provider,
connection_name, url, author, external_id, source_created_at, source_updated_at}, text_path, file_path,
sha256_text, sha256_file, versions:[{version, created_at, edited_by, text_path}]}], memory_count,
decision_count, entity_count, relationship_count, files[{path, sha256, bytes}]}`.

Front matter in each Markdown file: `id, title, created, updated, tags, source_type, source_url, author,
visibility, sensitivity, space, owner` (YAML; values escaped). Body = the item's current full text — read
it from the newest evidence row / stored text the pipeline indexes (Phase 4 made editor and pipeline use
the same row), **not** reassembled from spans. File names: slugified title + `--` + first 8 chars of the
id (no collisions, stable).

**Scope and permissions:**
- `personal`: items **created by the caller** (`created_by = caller`) that they can still read, their
  private items, their own memory records/decisions. Any member.
- `workspace`: everything the caller can read (the shared read rule — admins without a confidential grant
  still don't get confidential items; private items of others never). Admins/owners only.
- Every query goes through `access.DocReadPredicate` / `Checker`; add the new export paths to the
  `TestReadSeamsApplyTheRule` seam list.

**Async jobs:** new table (migration) `export_jobs(id, org_id, requested_by, scope, status
queued|running|completed|failed|expired, progress jsonb, item_count, bytes, storage_path, sha256,
error, created_at, started_at, finished_at, expires_at)`. Run with the same SKIP LOCKED + lease pattern as
`internal/application/services/ingestion_retry.go` / the AI worker (small pool, e.g. 2 workers) — reuse,
don't invent. Stream the ZIP to object storage (the existing storage interface used for uploads) with
`archive/zip` writing directly to the storage writer — never build the whole archive in memory. Expire
downloads after 7 days (hygiene sweep deletes the object and marks `expired`). Bill nothing (exports are
the user's right); rate-limit job creation (e.g. 3 running per user, 10 per day).

**API** (document in both OpenAPI copies; add to the public token API only for the `export` scope if you
keep parity with today's `/knowledge/export`):
- `POST /exports {scope}` → `{id, status}`; `GET /exports` (caller's jobs; admins see workspace jobs);
  `GET /exports/{id}`; `GET /exports/{id}/download` → short-lived signed redirect or streamed body;
  `DELETE /exports/{id}` (cancel/delete).
- Keep `POST /knowledge/export` and `/knowledge/export/zip` working (small, synchronous, selected ids) —
  re-implement them on the same v2 writer so formats don't diverge; cap item count and size.
- MCP `export_knowledge` tool: switch to v2 for selected ids, or return a link to an export job for large
  sets.
- Audit-log create/download.

**Download my data (self-service):** a member-callable endpoint (e.g. `POST /me/data-export`) that creates
a `personal` export job and additionally includes the profile/auth-event/session/notification data that
`compliance.ExportUser` collects today (reuse its queries). Keep the admin DSR path for exporting *another*
member's data (`/admin/compliance/users/{id}/export`), now including their knowledge (personal scope as that
user). Update Settings → Compliance and the Export page.

**Web (`/export`):** "Export everything" (workspace, admins) and "Export my knowledge" (personal) cards
with a jobs list (status icon + label, progress, size, created, Download, expires), a "Download my data"
section, and the existing import section (7B). Reference layout: `docs/cyndra-reference/README.md`,
primitives in `components/page/primitives.tsx`. Poll while a job is running.

**Tests:**
- Writer unit tests: front matter escaping, slug/id file naming, checksums file correct, versions written,
  binary file byte-exact.
- Integration (Postgres): personal vs workspace scope contents; read rule (confidential/restricted/private
  absent for a member without access — reuse `seedReadAccess` from
  `internal/integration/read_access_integration_test.go`); job lifecycle incl. lease expiry; expiry sweep;
  audit rows; member can't create a workspace export (403).
- Mutation check: drop the read predicate from the export query → test fails.

### Workstream 7B — Import + round trip (after 7A's format is merged in the working tree)

**Importers** (new package, e.g. `internal/application/importer/` with one adapter per format, sharing a
"normalized item" model → ingestion):
1. **Breno v2 ZIP** (and v1 JSON bundle): verify `checksums.sha256` (reject tampered archives with a clear
   error), create items with original title, timestamps (`created_at`/`updated_at` preserved — add an
   ingestion option for "imported timestamps"), tags, collections (create missing), visibility (private
   only for the importing user's own items; others' private items should not exist in a workspace export),
   sensitivity (only labels the importer may set — otherwise downgrade to the highest allowed and report),
   space (map by name if the importer can write to a space with that name; else none, report), owner
   (map by email to an existing member; else the importer, report), provenance (keep as read-only "imported
   from" metadata; don't re-link to connections), original files (re-ingest the file so extraction/
   embeddings regenerate; keep `original_filename`/`mime`), versions (store as `document_versions`),
   memory records and decisions (re-create in the target workspace, owned by mapped users).
   **Dedupe on re-import:** store `imported_from{workspace_id, item_id}` (migration: column or table) and
   upsert by it, so importing the same archive twice creates nothing new.
2. **Obsidian / Markdown vault** (folder ZIP): parse YAML front matter (`tags`, `aliases`, `created`,
   `updated`/`modified`, `title`), inline `#tags`, `[[wikilinks]]` → store as links between imported items
   (the app has `document_links` — reuse) after all items exist; attachments referenced by `![[...]]` →
   upload as file items linked from the note; folder path → a tag or collection (pick one, document it).
3. **Notion export** (Markdown & CSV ZIP): page `.md` files (strip the 32-hex id suffix from titles),
   nested folders = page hierarchy (keep as a collection or tag path), databases exported as CSV → one item
   per database (table text, like the CSV extractor) plus rows if small, attachments as files.
4. Optional: Evernote `.enex` (XML; ENML → Markdown) if time allows.

**API & UI:** `POST /imports` (multipart upload or a prior-upload reference, `{format: auto|breno|
obsidian|notion}`), async job like exports (`import_jobs` table), `GET /imports/{id}` with a report
(created, updated, skipped duplicates, warnings like downgraded sensitivity or unmapped owners). Bill
ingestion as today (pages), but show the estimated coin cost before confirming large imports. Web: import
section on `/export` with format auto-detect, progress and the report.

**Round-trip test (acceptance):** in one integration test, seed workspace A (notes with versions, an
uploaded PDF with original file, a synced item with provenance, tags, a collection, a space, a private
item for the exporting user, memory, a decision, entities); export A (workspace scope as admin); import
into empty workspace B; assert equal item count (minus items the exporter couldn't read), titles, tags,
timestamps, original file bytes (sha256), versions, collections, memory/decision counts; import again →
zero new items. Add a fixture-based test per importer (small Obsidian vault and Notion export under
`testdata/`).

### Workstream 7C — Self-service deletion + complete purge (parallel with 7A)

1. **Account deletion (self-service):** `DELETE /me` with typed-email confirmation (+ MFA if enabled),
   available in Settings (Profile/Security). Semantics to implement (document them in the UI):
   - the user's **private items**, personal memory and drafts are purged (reuse the Phase 4 item purge);
   - their **workspace items stay** (they're the workspace's knowledge) with `created_by` set to NULL and the
     owner shown as "Former member" — offer an option to delete their workspace items too if they are the
     sole owner of the workspace;
   - memberships ended, sessions and tokens revoked (Phase 2 revocation already runs on erase — keep),
     OAuth grants revoked (Phase 6 `Revoke*TokensSQL` covers grants), push device tokens deleted, then the
     user row anonymised/deleted (`compliance.EraseUser` — extend, don't duplicate);
   - if the user is the **sole owner** of a workspace: require transferring ownership or deleting that
     workspace first (clear error listing the workspaces);
   - send a deletion receipt email (Resend is optional in dev — log when unset).
2. **Workspace purge completeness** (`workspacesecurity.PurgeDeleted`):
   - fix the non-cascading `users.active_org_id` FK (migration: `ON DELETE SET NULL`);
   - for the ~44 tables with `org_id` but no FK (generate the list from `information_schema` in a test),
     either add `ON DELETE CASCADE` FKs (migration) or delete explicitly in the purge — prefer FKs so new
     tables can't be forgotten, plus a test that fails when a table with `org_id` has neither;
   - delete object-storage files under the workspace's prefixes, Neo4j nodes/edges for the org (best effort
     with logged retries; record leftovers), Redis keys for the org (rate limits, sessions);
   - write a deletion receipt (counts per table, timestamps) to an append-only `deletion_receipts` table that
     survives the org row (no personal data in it) and email it to the owner;
   - legal hold blocks purge (already respected in the hygiene purge — keep the same rule here).
3. **Tests:** a purge integration test that seeds every org-scoped table (use the information_schema list +
   minimal valid rows; skip tables needing complex parents only with an explicit allowlist and a comment)
   and asserts **zero rows remain** in all of them after purge, files gone from a local storage dir, Neo4j
   cleared (gated on `TEST_NEO4J_URI` like the existing live test). Account deletion test: private items
   purged, workspace items kept with NULL owner, tokens/grants/sessions dead, sole-owner guard.

**Phase 7 commit:** `Phase 7: portability — lossless export, import and round trip, complete deletion`.
Update inventory M7 rows + M8 "Deletion purge" row.

---

## Phase 8 — Retrieval quality (M6)

**Goal:** search and answers find the right things, filtered the way the user asks, measured in CI.

**Current state:** `internal/application/search/` — `keyword_retriever.go` (`ILIKE '%<whole query>%'`,
flat score 0.80), `semantic_retriever.go` (pgvector HNSW, fine), `graph_retriever.go` (read-rule filtered
after Cypher LIMIT), `metadata_retriever.go`, `hybrid_retriever.go` + `ranking_service.go` (fixed-weight
fusion, top 15), `query_analyzer.go` (extracts org/filename nobody uses). Filters exist only in the MCP
`search` tool and are applied **after** retrieval (`internal/application/knowledgeapi`). Evals:
`internal/eval/eval_test.go` + `testdata` (6 guard cases), `temporal_eval_test.go`; live baseline
`docs/baselines/retrieval-baseline.md` (9 questions, hit@3 66%). REST `/search/query` results carry no title.

### Workstreams

**8A Full-text keyword arm.** Migration: a generated `tsvector` column on the indexed text (the evidence
chunk table that holds `chunk_text` — `evidence_chunk_embeddings.chunk_text` today; confirm which table the
semantic arm reads and index the same unit) using `to_tsvector('simple', …)` (multilingual-safe) or
per-language config if you store language; GIN index; `websearch_to_tsquery` for the user query; score with
`ts_rank_cd`, normalised. Keep the read predicate (`access.DocReadPredicate`) in the SQL. Phrase and prefix
handling for codes/ids (e.g. `zebra-123`): add a trigram (`pg_trgm`) fallback for short tokens and
identifiers.

**8B Filters inside retrieval.** Add `Filters{space_ids, source_providers, source_types, mime_types,
tags, owner_ids, date_from, date_to (on source_updated_at or created_at), visibility}` to
`StructuredQuery` and apply them **in each arm's SQL** (and in the graph arm's document resolution) so top-K
is computed after filtering. Plumb through `/search/query`, `/search/ask(+stream)`, MCP `search`, the REST
token API, SDKs, and the chat UI (a filter bar: space, source, type, date). Add `title`, `url`
(`/knowledge/:id`), `source` to REST search results (spec + SDK types + drift tests).

**8C Fusion.** Replace fixed weights with reciprocal-rank fusion (k≈60) across arms, keep a freshness tie
breaker; make it switchable by config for A/B against the eval set. Only ship if the eval improves.

**8D Evals in CI.** Build a seeded corpus (50–100 small documents across types/sources, deterministic, under
`internal/eval/testdata/corpus/`) and a golden set of **≥50 questions** with expected document ids
(include paraphrases, identifier lookups, filtered questions, temporal questions, "not in the knowledge"
questions). Retrieval metrics: hit@1, hit@3, MRR — run with a **deterministic local embedder** in CI (a
hashing/BoW embedder behind the existing embedding provider interface) so CI needs no API key; run the same
set nightly with the real embedder. Faithfulness: for answers, check each cited passage contains the claim
(LLM-graded nightly with the real model; in CI, assert citations are a subset of retrieved ids and every
sentence with a citation marker has ≥1 citation). Gate CI on hit@3 ≥ 80% and MRR ≥ 0.65 for the
deterministic run; record nightly real-model numbers in `docs/baselines/`.

**8E Latency.** Measure retrieval p95 and ask p95 at 10k docs (reuse `docs/baselines/load-ladder.md`
method); targets retrieval ≤ 200 ms, ask ≤ 10 s.

**8F Small fixes carried from earlier phases:** reopened conversations show citations (return evidence ids
with each answer in `/search/conversations/{id}` and render them); graph arm applies LIMIT after the read
filter (over-fetch then trim).

**Tests:** per-arm unit tests (tsvector ranking order, identifier match), filter exclusion tests per filter
type and per arm (+ mutation check), eval gate test, REST/MCP/SDK shape tests updated.

**Phase 8 commit:** `Phase 8: retrieval quality — full-text arm, filters in retrieval, fusion, eval gate`.

---

## Phase 9 — Scale proof (M9)

**Goal:** prove 1,000 connected sources run on schedule, fairly, within resources — through Nango.

**Current state:** durable sync queue + worker pools + caps + metrics + webhooks done (Phase 5;
`internal/connector/infrastructure/sync_queue.go`, `application/engine.go`, `worker_pool.go`,
`scheduler/`, Grafana panels under `infra/`). Load harness `apps/api/cmd/loadtest` (fake provider, replicas,
restarts) ran 100 connections and a compressed 1,000-connection run — **not** through Nango, not hourly,
no DB CPU measurement. Nango is a single replica (`infra/k8s/nango.yaml`, `infra/docker/nango`), reconcile
polls every 15 min, no auth webhooks. Caps are concurrency limits, not request budgets.

### Workstreams

**9A Per-provider request budgets.** Token-bucket limiter keyed by (provider, org) and (provider, global)
in Redis, consulted by the provider HTTP clients (the typed HTTP error layer from Phase 5 is the right
seam); defaults per provider from published API limits (document the table); on exhaustion, defer the job
(`next_attempt_at`) instead of sleeping. Metrics: budget waits by provider. Tests with a fake clock.

**9B Nango at scale.** Helm/k8s: run Nango server with ≥2 replicas behind a service, its DB/Redis sized and
backed up (coordinate with Phase 10 backups); configure Nango **auth webhooks** (connection created/
refreshed/failed) → a signed endpoint in `internal/integrations` that updates connection state immediately
and enqueues a first sync; reduce `ReconcileAll` to a slow safety net (e.g. hourly). Verify proxy
throughput with the load harness pointed at a Nango proxy fronting the fake provider.

**9C Acceptance load test** (from the inventory): 1,000 connections across 50 workspaces (one with 500, 49
with ~10), **hourly** policy, run ≥ 3 hours (or a time-compressed equivalent that preserves per-connection
interval/worker ratios — document the math), 2+ API replicas, rolling restart mid-run, through Nango proxy.
Pass: p95 schedule lag < 5 min; no sync exceeds its timeout; goroutines and RSS < 2× baseline; zero lost
jobs; small-workspace lag unaffected by the large one; Postgres CPU < 60% (capture with `pg_stat_statements`
+ container metrics); write results to `docs/baselines/1000-connections.md` with graphs/numbers and the exact
command. Add a reduced version (e.g. 100 connections, 10 minutes) as a nightly CI job.

**9D Content edge cases found in Phase 5:** Slack/Teams per-message items instead of per-sync digests (so
deletions/edits map 1:1; use message ts as external id; thread replies grouped under the parent), Slack
`message_deleted`/`message_changed` events via the webhook path; Drive cursor tie-break (use
`modifiedTime` + file id ordering, or the Drive Changes API with a page token); native OAuth reconnect
carrying the connector id in the signed state; cap-aware deletion propagation (paginate full listings across
batches instead of a fixed cap, or use provider change feeds).

**Phase 9 commit:** `Phase 9: scale — request budgets, Nango at scale, 1,000-connection acceptance run`.

---

## Phase 10 — Production readiness (M8, M10)

**Goal:** safe to operate: isolation enforced by the database, recoverable, observable, tested end to end.

**Current state:** RLS ENABLE+FORCE on ~29 tables; ~59 tenant tables without; production refuses to boot
unless `DB_RLS_ENFORCE=true`, non-superuser role and encryption key (Phase 2); CI (`.github/workflows/
ci.yml`) runs tests as the postgres superuser; 23 of 24 Playwright specs are mocked (`apps/web` e2e);
`infra/k8s/cronjob-backup.yaml` dumps to an emptyDir as `brainers_app` (fails on forced RLS, discarded);
migrations run at API startup (`migrations.go` `RunMigrations`, 30s timeout, no advisory lock, app role
lacks DDL in k8s); tracing package exists but no end-to-end OpenTelemetry; credential key rotation absent.

### Workstreams

**10A RLS everywhere.** Generate the list of tables with an `org_id` (or `workspace_id`) column; add
`ENABLE` + `FORCE ROW LEVEL SECURITY` and the standard `app.current_org` policy (copy the pattern from the
existing RLS migrations, e.g. 076–077, 087) in one migration; handle tables legitimately read across orgs
(global catalogs, OAuth clients, webhook routes) with explicit policies and comments. Add a test that queries
`pg_class`/`pg_policies` and fails if any table with `org_id` lacks forced RLS (allowlist with reasons).
Run the **whole test suite as a non-superuser role** with `DB_RLS_ENFORCE=true` in CI (create the role in
the CI DB setup); fix every failure — they are real cross-tenant leaks or missing `WithOrgID` contexts
(background workers, schedulers, webhooks must set the org before touching tenant tables).

**10B Migrations as a job.** Move `RunMigrations` out of API startup into a dedicated command
(`apps/api/cmd/migrate`) run as a privileged migration role, guarded by `pg_advisory_lock`; k8s: a
pre-deploy Job/Helm hook; docker-compose dev: keep auto-migrate behind a flag (`MIGRATE_ON_START=true` in
dev only); API refuses to start in production if the schema version is behind (check the migrations table).

**10C Backups + restore drill.** Postgres: scheduled `pg_dump`/`pg_basebackup` or WAL archiving with a
backup role that has `BYPASSRLS` (only that role), shipped to object storage with retention and encryption;
Neo4j dumps; object-storage versioning or replication; Nango DB backup. Write `docs/runbooks/restore.md`
and actually perform a restore into a scratch environment, recording time-to-restore and verification
queries (row counts, a document opened, a search answered). Add a scheduled backup-verification job.

**10D Unmocked end-to-end tests.** A Playwright project that runs against a real API + DB in CI (docker
compose services in the workflow): sign up → upload a file → wait for processing → ask a question and see a
citation → open the item → export (personal) and download → delete account. Keep mocked specs for UI-only
behaviour, but the critical path must be real. Also a real MCP flow in CI (initialize → capture_note →
search → fetch) using a scripted client.

**10E Observability.** OpenTelemetry tracing across HTTP → BFF → API → ask pipeline stages → DB → LLM
calls, and for ingestion and sync jobs (trace id in logs); export to the existing Grafana stack (Tempo or
OTLP collector); dashboards for ask latency by stage, ingestion throughput/failures, sync lag; alerts on
SLOs (ask p95, schedule lag p95, error rates, queue depth).

**10F Secrets and keys.** Credential encryption key rotation: versioned keys, re-seal job that re-encrypts
connector credentials/BYO model keys/MFA secrets with the new key, then retires the old one; document the
procedure. Remove remaining dev defaults from production paths; scan with gitleaks (already in CI — keep it
green).

**10G Remaining hardening carried forward:** entity/relationship cleanup per item on pipeline re-runs
(clear the item's previous extraction before writing new — FKs from migration 038 now allow it);
leader-gate or idempotency for the hygiene purge; "delete permanently now" for items in trash (owner or
admin, audit-logged, respects legal hold); mobile "Only me" option, item detail screen, share
extension/intent; quarantine for `IsServiceAccount` leftovers (remove the unused claim).

**Phase 10 commit:** `Phase 10: production readiness — RLS everywhere, migrations job, backups, real e2e, tracing`.
Then re-run every milestone's acceptance criteria and update the inventory honestly; M10 is done only when
M1–M9 acceptance criteria pass.

---

## Definition of MVP done

All ten milestones meet their acceptance criteria in `feature-inventory-and-milestones.md`, verified by
tests in CI plus the recorded live/acceptance runs, and the inventory doc shows ✅ with evidence links. Then
ask the owner about merging `cyndra-replica` (and their `feat/breno-ai-landing` branch) into `main` — never
merge without their explicit go-ahead.
