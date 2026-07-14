# Evidence — Knowledge Spaces & Per-object Sharing (ADR-010, blueprint 6.1/6.4)

**Requirement (carried from Gate G6, scheduled before P8):** knowledge inside
one org can be partitioned into spaces; restricted knowledge is invisible to
non-members across the read paths; per-object shares re-grant access.
**Verdict: PROVEN LIVE** (2026-07-13/14, two-user demonstration below).

## The live demonstration (org "Wire Test Two's Organization")

| Step | Actor | Observed |
|---|---|---|
| Create restricted space `leadership` | **User A** (wiretest2) | space `b799b917…`, A seeded as owner |
| Upload `strategy-2027.md` (secret: Lisbon EU office, "Project Atlantic") | A | doc `c3534ca9…` processed by the real pipeline |
| Move doc into `leadership` | A | `PUT /documents/{id}/space` → assigned |
| Ask "Where will Brainers Labs open its first EU office and what is the codename?" | **User B** (teammate, NOT a member) | **refusal** — "Insufficient information", confidence 0, sources 0 |
| Ask the same question | **A** (owner) | *"…first EU office in Lisbon… codename … Project Atlantic [Chunk ID 63610e7c…]"* — grounded, cited |
| Share the doc with B (6.4) | A | `POST /documents/{id}/shares` → share `d57b0722…`, granted_by = A |
| Ask again | **B** | **the same grounded, cited answer** — access via the share, same chunk citation |

Same org, same question, same second: the only variable is the ADR-010
predicate. B saw nothing before the share and everything after it — and the
grounding auditor confirmed both states honestly (refusal was a *true*
refusal, not a low-confidence answer).

## Where the law lives

One SQL fragment — `spaces.DocReadPredicate` — composed by every read seam:
semantic arm (chunk embeddings), keyword arm, metadata arm, document get/list.
A conformance test (`TestReadSeamsUseThePredicate`) fails CI if any seam drops
it. RLS remains the untouched org wall (043 adds FORCE RLS to the new tables).

## Explicit v1 limitations (carried, not hidden — see ADR-010)

- Entity graph stays org-wide (names visible in the Knowledge Map; content
  and citations are space-filtered). Carried to P8 hardening.
- Digest agents read org-wide by design (org-level artifact).
- Shares are documents→users, read-only; write ACLs are future work.
- Space management UI is API-only in v1; frontend surfaces are a follow-up.
