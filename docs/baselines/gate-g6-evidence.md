# Gate G6 Evidence — Collaboration & Org Depth (P6)

**Requirement:** two users in one org resolve a contested fact with attribution.
**Verdict: PASSED** (2026-07-12, live two-user demonstration).

## The live demonstration (conflict `3a5e839c…`)

| Step | Actor | Observed |
|---|---|---|
| Ask "What platform hosts the frontend in production?" | User A (Wire Test Two) | grounded answer |
| Correction 1 | **User A** | "The production frontend is hosted on **Vercel**" — stored as an attributed claim |
| Correction 2, contradicting | **User B** (Teammate Two) | "…runs on **Kubernetes** as the cb-frontend deployment" |
| Automatic detection | system | conflict opened `pending_review`, **both claims attributed** (`author_a=9122ebdc…`, `author_b=aaaaaaaa…`); trust alert raised; dashboard conflict count reflects it |
| Resolution with reasoning | **User B** | "…Kubernetes… (see infra/k8s manifests). Vercel was evaluated but never adopted." — resolver identity taken from the **authenticated session**, not the payload |
| Memory finalization | system | resolution became the authoritative correction memory (authored by B); contested claims superseded |
| Re-ask ("Where does the production frontend run?") | User A | *"The production frontend runs on Kubernetes as the cb-frontend deployment [long_term memory]"* — **the resolved truth wins** |
| Discussion | both users | attributed comment thread on the conflict (`knowledge_comments`), display names resolved |

## What was built vs reused

- **Reused:** the trust layer's conflict model (`knowledge_conflicts`,
  DetectAndLogConflict/Resolve, alerts, routes) existed since H-phase — it had
  simply never been connected to *user*-contested knowledge.
- **Built:** contested-correction detection in the learning loop; author
  attribution on corrections (`Provenance.CreatedBy`, author-scoped claim keys
  so contesting claims never overwrite each other — ADR-009); resolution →
  memory finalization (authoritative record + superseding); attributed
  comments (migration 041) with endpoints.

## Defect caught during the gate run

Both users' corrections initially shared one memory key (`correction:<history>`),
so claim B silently overwrote claim A — detection fired first, masking it.
Keys now include the author: contested claims are preserved side by side.

## Phase items

- 6.2 comments/discussions ✅ (documents/entities/conflicts, attributed)
- 6.3 contested facts → attributed resolution ✅ (the gate demonstration)
- 6.1 departments/projects as intra-org scopes — **carried**: org-level
  isolation is proven (RLS everywhere); sub-org knowledge spaces touch every
  read path and are scheduled as their own leg before P8
- 6.4 ownership/sharing — partially: authorship now travels with corrections,
  resolutions, comments, merge/discovery decisions; per-object ACL sharing is
  carried with 6.1
