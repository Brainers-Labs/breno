# ADR-010: Intra-org Knowledge Spaces & Per-object Sharing

**Status:** Accepted (2026-07-13) · **Blueprint:** §6.1 (departments/projects as
scopes), §6.4 (ownership & sharing) · **Carried from:** Gate G6 · **Blocks:** P8

## Decision

Knowledge inside an organization can be partitioned into **spaces**
(departments, projects, leadership circles). A document belongs to at most one
space; documents without a space live in the **org commons**, visible to every
org member — which keeps 100% of existing behavior unchanged by default.
Restricted knowledge can additionally be **shared per object** with individual
users.

### The boundary question: spaces vs RLS

The one decision everything else hangs on: **RLS stays the tenant wall;
spaces are an application-layer predicate.** They are different kinds of
guarantees and we refuse to blur them:

| | Org boundary (RLS) | Space boundary (this ADR) |
|---|---|---|
| Enforced by | Postgres policies (FORCE) | one shared SQL predicate at the read seams |
| Depends on | connection's org GUC | request identity (user id) + membership + shares |
| Failure mode | fail-closed at the DB | fail-closed in the seam predicate |
| Who crosses it | nobody, ever | org admins, background pipeline (org-scope by design) |

Space access is a function of *who is asking* (membership joins, share
grants). Pushing that into RLS would require a per-request user GUC and
policies that blind the ingestion pipeline, consolidation workers, and digest
agents — all of which legitimately operate org-wide. An app-layer predicate,
defined once and reused verbatim by every read seam, keeps user-visibility
concerns out of the tenancy machinery that G-phase hardening already proved.

### Access rule (read)

A user U may read document D iff any of:

1. `D.space_id IS NULL` (org commons), or
2. D's space has `visibility = 'open'` (an org-visible shelf — grouping
   without secrecy), or
3. U is a member of D's space (any role), or
4. a `knowledge_shares` row grants U read on D (§6.4).

The predicate is exposed as **one Go constant** (`spaces.DocReadPredicate`)
parameterized on the document alias and the user-id placeholder, so every
seam compiles in the same SQL and a grep for the constant enumerates exactly
where space law is enforced.

### Schema (migration 043)

- `knowledge_spaces` — org_id, slug (unique per org), name, description,
  `visibility ∈ {open, restricted}`, created_by, soft delete.
- `knowledge_space_members` — space_id, user_id, `role ∈ {owner, contributor,
  viewer}`; owners manage membership.
- `documents.space_id` — nullable FK; NULL = commons.
- `knowledge_shares` — object_type ('document'), object_id, subject_type
  ('user'), subject_id, permission ('read'), granted_by. Extensible to other
  object types and subjects later; v1 is deliberately documents→users, read.

### Read seams covered (v1)

1. Semantic retrieval arm (`evidence_chunk_embeddings` similarity)
2. Keyword retrieval arm
3. Metadata retrieval arm
4. Document list/get APIs

Ask Brain flows through arms 1–3, so answers can only cite chunks the asking
user may see. `StructuredQuery` gains `UserID`, populated from the
authenticated request context — never from the payload.

### Explicit v1 limitations (carried, not hidden)

- **Entity graph is org-wide.** Entities/relationships extracted from a
  restricted doc remain visible in the Knowledge Map (names, not content).
  Citations and answer content ARE space-filtered. Graph-projection filtering
  is carried to the P8 hardening list.
- **Memory tiers are unchanged** — corrections are already author-attributed;
  org-tier memories are org-visible by design.
- **Digest agents read org-wide** — the weekly digest is an org-level
  artifact produced by the platform, not by a user session.
- Roles beyond read (contributor/owner write semantics) gate space
  *management* in v1; per-object write ACLs are future work.

## Consequences

Default behavior is identical until someone creates a space and moves a
document into it. The pipeline needs no changes (ingestion writes to commons
unless a connector/upload targets a space). Every future read path MUST use
`spaces.DocReadPredicate` — enforced by review and a conformance test that
greps the retriever SQL.
