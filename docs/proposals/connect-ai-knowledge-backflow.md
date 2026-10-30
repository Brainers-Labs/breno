# Proposal: Knowledge backflow from connected AI tools (Connect AI v2)

**Status:** proposal — not decided, not scheduled
**Written:** 2026-10-26
**Origin:** review of what "an AI tool is connected to Breno" actually does today, against the
MVP promise ("your knowledge stays with you") and the provenance honesty bar.

## Today, precisely

Connecting Claude/ChatGPT/Cursor means a personal token (or OAuth 2.1 dynamic-client flow)
bound to the MCP server at `/mcp`. The server exposes eight real tools
(`apps/api/internal/interfaces/mcp/tools/`):

- Read: `search`, `fetch`, `read_document`, `list_documents`, `list_sources`,
  `ask_knowledge`, `export_knowledge`
- Write: `capture_note`, `capture_url` (only with the token's write scope; viewers refused;
  200k-char cap on model-written text)

Both directions behave correctly under the shared read rule, and tokens die with
membership, revocation, erasure or workspace deletion. The *preservation* semantics:
Breno preserves what is deliberately captured into it — via upload/import, source
connectors, or the AI's two capture tools. Nothing from the AI tool flows in
implicitly, which is by design ("propose, don't absorb").

## Gaps, in order of importance

### 1. MCP-captured knowledge is indistinguishable from human-typed knowledge

`capture_note` attributes the item to the token's user and sets
`source_type = note` — the same label a note typed in the UI gets
(`attributed(ctx, user, visibility, docattr.SourceNote)`). The audit log records that an
MCP call happened, but the **item's own provenance never says a model wrote it**, which
transport, or which client. For a platform whose core claim is provenance, the knowledge
record must not be able to overclaim about its own origin.

**Fix (small):** thread the transport into `docattr`'s attribution context at the MCP
capture surface — e.g. provenance `captured_via: mcp://capture_note, client: <agent>`,
rendered on the item page, in citations, and kept in version history/audit.

### 2. The conversation itself cannot be preserved (no "session as a source")

An AI chat is now where organizational knowledge is born — and those chats are
ephemeral by default. Breno treats meetings as a capture type with an analysis pipeline
(summary, decisions, action items); an AI session has no equivalent. Missing:

- a `capture_conversation`-shaped tool: a summary plus optional transcript reference,
  tagged as an AI session (participants: the human + the model);
- special-casing the share-link URLs of the major chat vendors inside `capture_url`, so
  "paste the share link" becomes a zero-protocol capture path.

### 3. Nothing tells the agent to propose captures (cheapest fix)

The tools exist, but no guidance tells an agent that proposing a capture is part of its
job. The token configs issued by `/connect-ai` should carry one instruction line —
"when a conversation produces a durable decision, offer to preserve it as a note" —
turning every Claude/ChatGPT session into a latent capture opportunity.

### 4. MCP writes have no review gate

Exact-hash dedupe exists, but a model re-writing a decision each session with slightly
different wording produces near-duplicate drift rather than convergence. The
propose-then-approve cadence already exists in the graph machinery ("nothing changes in
your knowledge graph until you approve it"); MCP writes could land as *proposed items*
through the existing review/queue machinery instead of as final knowledge.

## Deliberately not proposed

- Auto-ingesting whole AI chat histories (violates propose-don't-absorb; provenance poisoning).
- Retro-fitting the AI's ghost "memory" as knowledge (unrecoverable provenance).
- Treating model-authored content differently in ranking (bias; unnecessary).

## Sequencing (suggested)

1. Capture provenance threading → hours of work, closes the honesty hole.
2. Token-config guidance line for propose-to-capture → minutes.
3. Share-link capture for chat conversations → small.
4. Proposed MCP captures riding the existing review queue → medium; reuses Approval machinery.

## Why this matters

Numbers 1+2 turn "an AI tool is connected" into the strongest differentiator available
in the category: **Breno becomes the place where AI conversations turn back into owned,
citable, permanent knowledge.**
