# ADR-016: Context engine, temporal memory and decision lineage

**Status:** Accepted (2026-09-25) · **Source:** Master Documentation 06 (Context Engine) §3, §6–§9 and
07 (Memory and Ontology) §2–§4; audit Phase 3.

## Context

Before this change:
- **Facts were overwritten.** Remembering a new value under an existing key overwrote the old one: there was no history, no
  validity window and no way to answer "what was true in March". That is exactly what 06 §7 forbids
  ("the system should not answer a historical question using the current policy") and 06 §9 ("never
  silently merge contradictory facts").
- **Decisions had no lineage.** The `decision_memory` table existed but had no timestamps of its own, no lineage and no links from meetings.
- **Answers didn't show their memory.** Answers didn't say which remembered facts or decisions they used.

## Decision

1. **Temporal memory (migration 079).**
   - Memory records gain:
     - `valid_from` and `valid_until`: when the fact was true
     - `observed_at`: when Breno learned it
     - `supersedes` and `superseded_by`
     - a verification state: unverified, verified or disputed
   - Remembering under an existing key follows three rules:
     - **Same value:** corroborates the current version.
     - **Different value:** supersedes it in one transaction. The old version keeps its content, moves to `key@<id>`, becomes Superseded and gets `valid_until` set to the new version's `valid_from`.
     - **New key:** creates the fact.
   - A version can't start before the one it replaces.
   - Every temporal query uses the same visibility rules (private memory, workspace, RLS) as ordinary reads.
2. **Decision lineage.**
   - Decisions gain `decided_at`, a status (active, superseded or reversed), `supersedes` and `superseded_by`, plus a source type and source ID.
   - Meeting recaps record each decision once per meeting, with the meeting as evidence.
3. **Context engine (`internal/contextengine`).** A deterministic pipeline (no model) compiles a **context packet** for each request.
   - **Intent parsing** recognises four kinds of question:
     - current
     - as-of a date ("in March 2026", "on June 3", "as of 2026-02-10")
     - changes since a date
     - why a decision was made
   - **Temporal filtering:** facts are taken as they stood at the time asked about. Later versions are labelled "not true at the time".
   - **Change feed:** replacements and endings come first, identical facts are de-duplicated, and the list is capped with a count of what was left out.
   - **Decisions:** matched by the question's terms plus relationship expansion from the packet's facts.
   - **Conflicts:** facts marked disputed or contested are shown and never merged.
   - The packet is rendered, with bounds, into the reasoning prompt, and **returned with the answer** (`context`) as visible provenance on the web (search and assistant) and on both phones.
   - The same packet feeds the agents' memory tool, so agents get temporal truth too.
4. **Answer hygiene.** Labels that models echo from the packet (section names, quoted fact lines) are
   stripped from answers, the same way invented chunk citations are.
5. **Answer time budget.** Answering makes several model calls (generate, critic, grounding audit) and
   routinely took about 28 seconds against a global 30-second limit. `/search/ask` now has a 90-second
   budget; everything else keeps 30 seconds.

## Consequences

- **Eval:** `internal/eval/temporal_golden.json` adds 14 temporal and decision cases, including the spec's Pricing A/B example. The eval requires 100% of them to be evidence-supported, with no forbidden answer offered.
- **Remember API:** returns an `outcome` (created, corroborated or superseded) and accepts `valid_from`. `GET /intelligence/memory/versions?key=` returns a fact's history.
- **Not yet done:**
  - detecting contradictions *across different keys* (it needs semantic comparison; the current model only protects same-key facts)
  - a verification workflow (who marks a fact verified or disputed)
  - graph-diff "what changed" over documents and entities, not just memory
  - persisting packets with the workflow runs that used them (`context_packet_id`)
  - the web Memory page showing version history
