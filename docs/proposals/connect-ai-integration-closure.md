# Proposal: Closing the AI-models connection gap (Connect AI closure)

**Status:** proposal — owner decisions recorded 2026-10-27 (see Decision log), not scheduled
**Written:** 2026-10-27
**Origin:** 2026-10-27 audit of what exists across digest machinery, the MCP surface and the
CLI (`digest_agents.go`, `interfaces/mcp/`, `apps/cli`), extending
[`connect-ai-knowledge-backflow.md`](connect-ai-knowledge-backflow.md).
Companion to that doc: backflow covers *what* may flow back; this covers *closing every
direction of the gap* — models reading Breno live, models writing compacted knowledge back
with in-AI approval, and the packaging (CLI, SDKs, registries) that makes connecting real.

## The gap, stated once

Today Breno's knowledge reaches models well (9 scoped MCP tools, OAuth 2.1 + DCR, personal
tokens, resources) but three things block the promise "your knowledge stays with you — and
works in every model":

1. The OAuth flow is built but **not proven live** against claude.ai/ChatGPT (docs admit it).
2. Compacted knowledge flowing back is one-directional and unapproved: capture tools write
   final knowledge with no review gate, and the org-scale compaction pipeline
   (Researcher → Writer → Critic → **human approval** → Publisher) exists but **nothing
   ever fires it**.
3. The distribution vehicle (CLI, SDKs, one-click installs, registry) doesn't exist beyond
   copy-paste configs.

## Thread A — Approval inside the AI environment (the anchor)

**Owner decision:** both halves. Hard server enforcement *and* the same expectation written
into agent-facing guidance.

### Hard half: two-phase capture drafts

`capture_note` (and later conversation-shaped capture) stops writing final knowledge over
MCP. Instead:

1. **`capture_note` → proposes.** Persists a *draft* server-side: exact compact text,
   provenance (token, transport, client hint, source context), target tags/visibility,
   status `proposed`, TTL 24h. Returns the draft id + preview.
2. **The model shows the draft to the user in the chat** — the user reviews exactly what
   will be sent to Breno, then approves or refuses in plain conversation.
3. **`capture_confirm(draft_id)` executes** only on an explicit user-approved call.
   Confirmed drafts run the normal ingestion path (DocumentIngestionService) with the
   backflow doc's provenance threading. Refused/expired drafts are refused honestly —
   `capture_confirm` on an expired id returns `CAPTURE_DRAFT_EXPIRED`, not a silent retry.
4. **Web belt-and-suspenders:** draft state is visible (and cancellable) in the existing
   approvals machinery — extend the approvals subject set with `mcp_capture`, alongside
   `action` and `workflow_step`. Nothing is confirmed unless either path did it.

This reuses the proven `prepare → confirm → execute` idiom (`internal/actions`,
`POST /actions/prepare`) and the HumanApproval-gate pattern
(`internal/agent/application/workflow_engine.go:349`) — an extension, not a fork.

Key properties:

- **Cannot be skipped:** no confirm call, no knowledge. Prompt-culture compliance becomes
  optional garnish, not the gate.
- **Survives sessions:** the draft lives server-side; the user can approve on web later if
  the chat ended.
- **Near-dup convergence, not drift:** re-proposals of the same settlement update/re-place
  the pending draft instead of minting a second item (exact-hash dedupe already exists;
  the draft stage is where convergence happens cheaply).
- **REST unchanged:** the public REST capture endpoints stay direct-write (they are
  human-driven). Only the MCP (model-driven) surface is gated.
- **Compatibility:** MCP `capture_note` changes semantics; acceptable now — OAuth against
  real clients is not yet proven live, so there is no installed base of MCP writers to
  break except the owner's own tokens.

### Soft half: the culture written down

- Tool descriptions for `capture_note`/`capture_confirm` instruct: *before confirming,
  show the user a labelled preview of exactly what will be stored and ask for a clear yes.*
- The `/connect-ai` token-config snippets carry the backflow doc's guidance line
  ("when a conversation produces a durable decision, offer to preserve it as a note —
  show it, get a yes, then confirm").
- The MCP prompts library (Thread D) ships a `propose-capture` prompt encoding the same
  cadence.

## Thread B — Prove the connection live (the actual gap)

The OAuth 2.1 server (`.well-known` resource + authorization-server metadata, DCR,
consent screen, refresh, revocation) is built. It has never been walked by a real client.

1. **MCP Inspector run** against `/mcp` (the docs flag this as missing) — scripted, then
   recorded in `apps/landing/content/docs/connect-ai/` "what has been tested".
2. **claude.ai custom connector** — add by URL, DCR, consent, list/call tools, OAuth-issued
   token honoured end-to-end.
3. **ChatGPT developer mode** — same walk.
4. **Claude Desktop** — OAuth connector route, and the config-file fallback via the CLI
   stdio bridge (`npx -y mcp-remote …` snippet already documented).
5. **Decide custom-scheme redirect URIs** (`cursor://`) — currently rejected. Needed for
   any Cursor deep-link install; a deliberate policy decision, not an accident.
6. **Fix what the walk finds** — expected to be small packet discoveries (metadata paths,
   redirect rules, CORS).

Exit criterion: every one of the five client configurations on `/connect-ai` works by
following its own printed instructions, and the docs' "not yet proven" caveats flip to
"proven on <date>, client <version>".

## Thread C — Make org-scale compaction actually run

The digest chain exists and is approval-gated. Three wires are missing:

1. **A trigger.** Routines launch agent definitions but not workflow templates; event
   triggers don't execute. Minimum honest fix: let routines target workflow templates
   (the scheduler already claims runs exactly-once via `ClaimRun`) so the seeded
   `weekly-org-digest` template can fire on a schedule — or submit it from the existing
   30s-tick poller. Fire only with the HumanApproval node intact.
2. **An honest critic.** `DigestCriticAgent` fails **open** (provider error/unparseable
   JSON → verdict pass; `digest_agents.go:147–157`). Make degradation honest: on critic
   failure the step degrades and suspends for human review, the approval has to carry the
   "critic did not run" fact. An automatic pipeline whose verifier rubber-stamps on outage
   is a provenance lie.
3. **The fetch summary.** MCP `fetch` returns no per-item compact (`read_document` does;
   `knowledge.go:355` vs `:417`). Models fetching a doc to summarize should get
   `ai_analysis_results.summary`. Tiny fix, closes a real inconsistency.

Deferred (associated backlog item, not this plan): persisting context packets with
workflow runs — the packet engine is correct, only its persistence is missing.

## Thread D — MCP prompts library (model-side culture surface)

`prompts/list` returns `[]` today. Ship a small, real library:

- `propose-capture` — encodes Thread A's cadence for any connected agent.
- `work-briefing` — "what changed since I last asked", riding list/search + memory changes.
- `digest-review` — turn a pending digest + findings into a structured approval read.

Plus resources polish already scoped in backlog ("MCP: resources and prompts").

## Thread E — The CLI becomes `breno`

**Owner decision: rename** to `breno` (no released artifacts exist; cost is docs + module
name + binary Use string).

1. **Rename** `brainers` → `breno` (cobra `Use`, module path, docs in
   `apps/landing/content/docs/connect-ai/cli.md`).
2. **Real commands riding the SDK** (replacing equal-named preview stubs): `ask`,
   `search`, `capture note|url`, `export`. The SDK already covers them; the CLI shell is
   empty where SDKs are full.
3. **`mcp token create|list|revoke`** — today tokens require the web app.
4. **Real sign-in:** loopback OAuth (RFC 8252) via the existing OAuth server — browser
   opens, localhost redirect, tokens in the OS keyring (`go-keyring` already a dependency).
   Removes the plain-stdin password prompt flagged in `cmd/login.go:26`.
5. **Honesty sweep:** the "working" commands (`events`, `trust`, `graph gds`, `plugins`,
   `goals/think/plan`) call routes whose backend existence is unverified — several belong
   to hidden scope. Either verify each route exists or stub/move them behind the same
   `--preview` honesty gate as the known stubs. A CLI must never print success on a 404.
6. **Release pipeline:** goreleaser (Windows/macOS/Linux, CGO off), attach to GitHub
   releases; `update` stops being a stub once a release exists. House rule applies:
   verify pipeline on a throwaway tag before trusting it.

## Thread F — Distribution polish

Execution report: `docs/proposals/connect-ai-thread-f-report.md` (2026-10-29).

1. **One-click installs** where clients support them: Cursor/VS Code deep links (needs the
   Thread B custom-scheme decision), the `claude mcp add …` one-liner on the page as a
   copy button.
2. **MCP health/discovery:** an unauthenticated endpoint describing the MCP surface
   (paths, auth mode, protocol versions) for registry checks.
3. **MCP registry submission** once B is proven live.
4. **SDK publishing:** TS SDK (`@brainers/sdk-ts`) is npm-metadata-ready — add a publish
   workflow; Go SDK's module path `company-brain/sdk-go` blocks external `go get` — fix
   path to `github.com/Brainers-Labs/…` when publishing.
5. **Claude/ChatGPT screenshots + a live demo endpoint** on `/connect-ai` after B.

## Sequencing (suggested)

| # | Thread | Why this order | Size |
|---|---|---|---|
| 1 | B — live OAuth proof | Everything downstream is unproven without it; unknowns surface now | small; unknowns unknown |
| 2 | A — two-phase capture drafts | The owner's anchor requirement; pure server-side work, testable with scripted clients | medium |
| 3 | C — digest trigger + honest critic + fetch summary | Automatic compaction becomes real with machinery that already exists | small–medium |
| 4 | D — prompts library | Cheap once A defines the cadence texts | small |
| 5 | E — CLI rename + commands + login + releases | The main pickup/distribution vehicle; depends on A/B for its connect story | medium–large |
| 6 | F — registry, deep links, SDK publish | Finishing; needs 1–5 done first | small |

## Decision log (owner, 2026-10-27)

- **Approval gate:** *Both* — hard two-phase capture drafts AND compliant instructions
  in tool descriptions/token guidance/prompts.
- **Scope:** *Everything* including CLI + packaging (all six threads).
- **CLI naming:** *Rename* `brainers` → `breno`.

## Why this matters

This is the MVP promise made literal: a model can **read** Breno live (proven, not
believed), **write back** only what a human saw and approved — inside the conversation
where the thinking happened — and **connect in one move** from the tool people already use.
Breno stays the place where AI conversations turn into owned, citable, permanent knowledge,
and stops being a distant database every model politely ignores.
