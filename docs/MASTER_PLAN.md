> **SUPERSEDED (2026-10-06) — historical record.**
>
> This is the "BrainOS" era roadmap (adopted 2026-07-11, declared complete 2026-07-14). It is
> kept for history. **The plan of record is now
> [`mvp/feature-inventory-and-milestones.md`](mvp/feature-inventory-and-milestones.md)**, after
> the owner's 2026-10-06 decision to narrow the MVP to **Knowledge Preservation & Portability
> — "Your knowledge stays with you."**
>
> Two naming notes for anyone arriving from this document: the product is now **Breno**, and
> the terms "Second Brain" and "BrainOS" used throughout are **retired** — Breno is an
> Intelligence Layer / Organizational Memory Layer, never a "second brain" or an "AI
> assistant". BrainOS+ was an internal codename only.
>
> The capability claims below ("100% Blueprint Declaration") describe the state at
> 2026-07-14 and were not re-verified against the current code; the MVP inventory is the
> honest current source.

# BrainOS Master Plan — Blueprint → Reality

> Canonical roadmap mapping the full "Second Brain" blueprint (Parts I–XI, §1–40)
> onto phased, gated engineering work. Adopted 2026-07-11. Supersedes the
> day-based hackathon roadmap for sequencing; the knowledge-layer-first
> strategy is unchanged.
>
> Classification of every blueprint item: **CODE** (build it), **PROOF**
> (built, must be proven with real data), or **DOC** (theory/narrative → ADR,
> design doc, or pitch artifact). Every one of §1–40 has exactly one home —
> see the traceability matrix at the bottom.

## Ground truth at adoption

- Architecture matches the blueprint's recommended design (graph-centric,
  hybrid storage, evidence-first): ~85% aligned.
- Code breadth: ~70%. Functionally proven with real data: ~40%.
- The intelligence tier (Memory, Reasoning, Graph entities, Trust, Twin) has
  processed **zero** real documents — blocked solely on a real `QWEN_API_KEY`
  and live connector credentials.

## Progress ledger (updated 2026-07-12)

| Phase | Gate | Status | Tag | Key evidence |
|---|---|---|---|---|
| **P0** | G0 | ✅ PASSED 2026-07-11 | `plan-p0-complete` | Real Qwen extraction (PRs #19/#23), first live connector GitHub (#24), grounded cited answer, dashboard 78/Healthy |
| **P1** | G1 | ✅ PASSED 2026-07-12 | `plan-p1-complete` | 3 live connectors (GitHub/Drive/Slack, #27), incremental sync fixed+proven (#25), chunk embeddings beat baseline hit@1 5×/MRR +68% (#28), confidence semantics (#29), event catalog (#26) |
| **P2** | G2 | ✅ PASSED 2026-07-12 | `plan-p2-complete` | Canonical identity layer 644→424 (#30), temporal edges + as-of queries 0→14→442 (#31), ADR-009 ontology, merge queue 21/19 decided, precision 100%-by-construction (#32) |
| **P3** | G3 | ✅ PASSED 2026-07-12 | `plan-p3-complete` | Context Orchestrator + memory tiers (#34–#36), A/B evidence: class-B 2/6→5/6, refusals 2→0, grounding parity (docs/baselines/context-orchestrator-ab.md); auditor sees orchestrator context (#37); loud retriever degradation + semantic retry (#38) |
| **P4** | G4 | ✅ PASSED 2026-07-12 | `plan-p4-complete` | Correction changes answers durably (GLM→Qwen demo), survives cross-lexical rephrasing via semantic recall (039); critic verdicts live (regen branch unit-only, carried); multi-hop connections; discovery 12 proposals→2 approved edges (#40–#45); evidence: gate-g4-evidence.md, DD-3 |
| **P5** | G5 | ✅ PASSED 2026-07-12 | `plan-p5-complete` | Weekly-org-digest ran unattended, suspended at HumanApproval, resumed on API approval, published + memorized (#46); engine defects fixed (step scaffolding, OrgID, context merge); evidence: gate-g5-evidence.md |
| **P6** | G6 | ✅ PASSED 2026-07-12 | `plan-p6-complete` | Two-user contested fact (Vercel vs K8s) auto-detected, attributed, resolved; resolution wins re-ask; attributed comments (041) (#47); evidence: gate-g6-evidence.md. **Carried before P8: 6.1 knowledge spaces + 6.4 per-object ACLs** |
| **P7** | — (parallel) | ✅ COMPLETE 2026-07-12 | `plan-p7-complete` | Decision surface (4 queues, honest loading) + palette coverage of all admin surfaces (#48); graph time-travel slider on the real as-of API (July 3→0, Now→200, live-verified) + full 15-type ADR-009 filter (#49). 7.4 canvas/voice → backlog by PM ruling |
| **Spaces/ACLs leg** | — | ✅ DONE 2026-07-14 | — | ADR-010: knowledge_spaces + shares (043), one predicate at every read seam (conformance-tested), live two-user proof — non-member refused / owner cited / shared user answered (#62); evidence: spaces-acl-evidence.md. Carried: graph projection filtering → P8 |
| **P8** | — | ✅ COMPLETE 2026-07-14 | `plan-p8-complete` | Load ladder published (hit@5 10/10 every rung, semantic p95 86ms at 10k, grounded answers 14/15) — caught & fixed HNSW multi-tenant recall collapse (044); pruning jobs live-proven; DD-4 infinite-context program; on-prem guide (#65) |

## 🏁 100% Blueprint Declaration (2026-07-14)

Every phase P0–P8 is complete; gates G0–G6 passed in strict order, each with
live evidence in docs/baselines/. The 40-section Second Brain blueprint is
delivered per the traceability matrix, with carried gaps named openly rather
than absorbed: critic regeneration observed only in unit tests, discovery
precision measured at small n, graph-projection space filtering, dynamic
runtime planning, digest cron scheduling, Neo4j canonical re-projection, and
the 100k ladder rung. These are the honest frontier, tracked for the next
cycle — the commitment of 2026-07-12 is fulfilled.

**Commitment:** the plan is executed strictly and in gate order until every
blueprint section (§1–40) is delivered per the traceability matrix — no
detours, no scope improvisation. Founder-confirmed 2026-07-12.

**Parked follow-ups (do NOT interleave; scheduled slots):**
- Neo4j canonical-id re-projection (approved merges should collapse graph
  nodes) → first item of the P3 leg touching graph reads
- Embedding-based merge candidates (`method='embedding'`) → P4.5
- Hybrid ranking-weight tuning (graph-edge crowding in top-5) → P4.2
- GitHub PAT rotation → founder action, still open

**P3 opening moves (tomorrow):**
1. DD-1/DD-2 design sketch folded into the orchestrator spec (§4/§5 → code)
2. Memory tiers on the existing memory module: working (Redis) / episodic /
   semantic / procedural schemas + promotion rules (3.2, 3.3)
3. Context Orchestrator service skeleton with explicit token budget (3.1)
4. Wire orchestrator behind a feature flag into Ask Brain; A/B on the eval
   harness is the G3 gate (assistant measurably better ON vs OFF)

## Phase 0 — Close the Loop (Days 0–3) 🔒 HARD GATE

Nothing below proceeds until G0 passes. Requires founder secrets.

| # | Work item | Proof of done |
|---|-----------|---------------|
| 0.1 | Real `QWEN_API_KEY` in `.env`; restart backend | Provider `Health()` green |
| 0.2 | Upload 3 real docs → extraction → entities | `ai_entities` > 0; Neo4j nodes > 0; Twin health > 20 |
| 0.3 | First live connector (GitHub PAT, real repo) | Commits/issues land as documents; sync checkpoint advances |
| 0.4 | Ask Brain returns grounded, evidence-cited answer | Trust record + citation chain in UI |
| 0.5 | Record everything (screenshots + video) | Demo spine for pitch Phase G |

**Gate G0:** one document has become an entity in the graph and been cited in
an answer.

## Phase 1 — Capture & Retrieval Hardened (Weeks 1–2) → §9 §10 §13 §26 §28

- 1.1 Dedup in pipeline: content-hash + near-dup via embeddings (§10)
- 1.2 Confidence-score semantics defined & stored per entity/relationship (§10, feeds §4)
- 1.3 Connectors 2–3 live: Slack, Google Drive (§9)
- 1.4 Incremental sync proven: source edit → delta lands via checkpoint (§28)
- 1.5 Retrieval baseline: RAG eval harness on the real corpus; publish scores; tune hybrid retrieval to beat baseline (§13)
- 1.6 Event catalog documented on existing outbox/ENS (§26)

**Gate G1:** eval score published; 3 connectors syncing; dedup collapsing repeats.

## Phase 2 — A Real Knowledge Graph (Weeks 3–5) → §7 §12 §25 §27

- 2.1 Ontology v1 (ADR): Person, Org, Project, Task, Event, Document, Concept, File + relationship vocabulary (§25 §12)
- 2.2 Entity resolution v2: alias tables, embedding-similarity merge candidates, human-confirm queue for low-confidence merges — retires `SimpleCanonicalizer` (§12)
- 2.3 Temporal links: valid-from/valid-to on edges; point-in-time queries (§12)
- 2.4 Edge confidence + provenance: every relationship carries evidence pointer + score (§12 §24)
- 2.5 Graph versioning: append-only edge history, soft-invalidate (§12)
- 2.6 Indexing pass: time, project, entity, importance, freshness (§27)
- 2.7 ADR-007 "Knowledge representation": graph as source of truth vs vectors/docs (§7)

**Gate G2:** entity resolution ≥90% precision on a labeled sample; a temporal
query answers correctly.

## Phase 3 — Context Orchestrator & Memory Architecture (Weeks 5–7) → §4 §5 §6 §16 §17 §18

The largest net-new build — the orchestrator box in the blueprint diagram
does not exist in the codebase yet.

- 3.1 Context Orchestrator service: given (user, task, conversation), assemble budgeted context from graph + vectors + memory tiers; explicit token budget manager (§16 §17)
- 3.2 Memory tiers on the existing memory module: working (session/Redis), episodic (interaction log w/ outcomes), semantic (promoted durable facts), procedural (playbooks) (§6 §18)
- 3.3 Promotion/demotion rules: episodic→semantic on repetition/confirmation; decay + archive stale (§18)
- 3.4 Compression: hierarchical summarization of old conversations/projects, expandable on retrieval (§17)
- 3.5 Memory ranking (recency × importance × relevance) feeding the orchestrator (§13)
- 3.6 Design docs: DD-1 data→wisdom ladder → score semantics (§4); DD-2 human cognition → what we imitate / refuse (§5)

**Gate G3:** assistant quality measurably better with orchestrator ON vs OFF
(eval harness A/B).

## Phase 4 — Reasoning & Learning (Weeks 7–9) → §14 §15 §19 §33(start)

- 4.1 Planner→Executor→Critic/Verifier loop; verification against evidence before answering (§14)
- 4.2 Graph reasoning: multi-hop traversal answers (§14)
- 4.3 Feedback capture in UI (correct/wrong + why) → learning loop ingests (§15)
- 4.4 Implicit learning: acceptance/click signals adjust memory ranking (§15)
- 4.5 Relationship discovery v0: propose edges from co-occurrence; human approval (§33)
- 4.6 DD-3: measurable definition of "knowledge → intelligence" (decision-support KPIs) (§19)

**Gate G4:** a user correction visibly changes a subsequent answer.

## Phase 5 — Agents & Autonomous Workflows (Weeks 9–11) → §20 §21

- 5.1 Named agent roles on existing infra: Planner, Researcher, Critic, Executor, Memory (§20)
- 5.2 Task decomposition → execution → verification → semantic retry/recovery (§21)
- 5.3 Human approval gates on side-effectful steps (§21 §24)
- 5.4 Flagship autonomous workflow: weekly org digest — what changed, what conflicts, what needs a decision

**Gate G5:** flagship workflow runs unattended, correct digest, pauses for
approval where required.

## Phase 6 — Collaboration & Org Depth (Weeks 11–13) → §22 §23 §28(conflicts)

- 6.1 Departments/projects as graph scopes; knowledge inheritance + isolation (§22)
- 6.2 Comments/discussions on entities & documents (§23)
- 6.3 Version history + approvals for knowledge edits; conflict resolution queue (§23 §28)
- 6.4 Ownership & sharing on top of existing RBAC/RLS (§22)

**Gate G6:** two users in one org resolve a contested fact with attribution.

## Phase 7 — UX Completion (parallel, Weeks 3–13) → §31 §32

- 7.1 Command palette (⌘K) (§32)
- 7.2 Dashboard as decision surface: open conflicts, stale knowledge, pending approvals (§31)
- 7.3 Graph view: ontology-type filters + time slider (needs 2.3) (§31)
- 7.4 Canvas view — backlog. Voice — backlog. (PM ruling: neither serves demo or first buyer.) (§32)
- Chat, search, timeline, documents, dashboards exist — polish only.

## Phase 8 — Scale & Frontier (Weeks 13+) → §33 §34 §35 §37

- 8.1 Scalability ladder: load tests at 100 → 1k → 10k users; publish per-tier baselines (§37)
- 8.2 Knowledge pruning/compression jobs: auto-archive stale, merge redundant (§33)
- 8.3 Infinite-context program: hierarchical memory + recursive retrieval + dynamic reconstruction (builds on Phase 3) (§34)
- 8.4 AOI north star: retrieval → understanding → decision support → autonomous execution (§35)
- 8.5 Private AI / on-prem deployment option (§29 extension)

## Cross-cutting tracks (always on)

- **T-Sec** (§29 §30): done-and-maintain — TLS, RLS, JWT, rate limits, audit,
  GDPR DSR, SOC2 evidence. Quarterly re-audit.
- **T-Platform** (§8 §11 §36): storage/architecture/tech choices done; keep
  the ADR log current; publish the architecture doc + diagram.
- **T-Docs** (§1 §2 §3 §38 §39 §40): Part I history/philosophies → pitch
  narrative (Submission Kit Phases A–D refresh). §39 research topics → one
  spike per week from a ranked backlog. §40 open questions → design-doc
  series DD-1…DD-6, one each, scheduled across Phases 3–6.

## Traceability matrix — §1–40, every item has a home

| § | Home | § | Home | § | Home | § | Home |
|---|------|---|------|---|------|---|------|
| 1 | T-Docs/pitch | 11 | ✅ done | 21 | P5 | 31 | P7 |
| 2 | T-Docs/pitch | 12 | P2 | 22 | P6 | 32 | P7 (+backlog) |
| 3 | T-Docs + P2 input | 13 | P1+P2+P4 | 23 | P6 | 33 | P4.5 → P8 |
| 4 | DD-1 (P3) | 14 | P4 | 24 | P0+P5 | 34 | P8 |
| 5 | DD-2 (P3) | 15 | P4 | 25 | P2 | 35 | P8 north star |
| 6 | P3 | 16 | P3 | 26 | ✅ + P1.6 | 36 | ✅ ADR log |
| 7 | ADR-007 (P2) | 17 | P3 | 27 | P2 | 37 | P8.1 |
| 8 | ✅ + arch doc | 18 | P3 | 28 | P1+P6 | 38 | this plan |
| 9 | P0+P1 | 19 | DD-3 (P4) | 29 | ✅ + P8.5 | 39 | spike/week |
| 10 | P0+P1 | 20 | P5 | 30 | ✅ maintain | 40 | DD-1…DD-6 |

## Gates & rules

1. Gates G0→G6 pass **in order**; a phase that cannot pass its gate does not
   hand debt downstream.
2. Every phase ends with a repo tag (`plan-p<N>-complete`).
3. Scope additions go to the backlog by default; only the founder unlocks
   scope, with the cost stated.
4. Naming: "BrainOS" stays an internal codename (BrainOS® is Brain Corp's
   registered trademark); public artifacts use the cleared name once chosen.

## Top risks

1. **G0 is hostage to the founder's API key** — the entire plan idles without it.
2. Solo founder + agents bandwidth — phases pause cleanly at gates.
3. Scope creep — Canvas, Voice, on-prem, marketplace stay parked until a
   buyer or the demo demands them.
4. Trademark/naming — see rule 4.
