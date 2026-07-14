# Knowledge Access Policies — Individuals, Organizations, and Admin Rules (V1)

**The requirement, in the founder's words:** organizations get role
management where the admin gives access and sets rules — a staff member
cannot access salary details, but HR can.

**The design principle:** we do not bolt on a permissions system; we extend
the one we already proved, layer by layer. Every layer below is shipped and
gate-tested except the last, which is V1's job.

## The four shipped layers (recap)

1. **Tenant wall** — Postgres FORCE RLS: org A can never read org B (H1.1).
2. **Spaces** — intra-org partitions with membership (ADR-010, #62).
3. **Object shares** — per-document read grants (ADR-010).
4. **RBAC + governance** — roles, permissions, mandatory policy enforcement
   on actions (Fix 3, H1.6).

What's missing is rule-based access by *content sensitivity* — layer 5.

## Layer 5: sensitivity labels + role grants (the salary example, concretely)

**Model (three small tables, one predicate extension):**

- `knowledge_labels` — org-defined taxonomy: `hr:compensation`,
  `finance:payroll`, `legal:privileged`, `exec:confidential`… Admins create
  them; a starter pack ships per template.
- Documents (and optionally spaces) carry labels — set manually, by
  connector rule ("everything from the BambooHR connector gets
  `hr:compensation`"), or suggested by the classifier agent and
  **human-approved** (never auto-applied silently — same discipline as
  relationship proposals).
- `label_grants` — role ↔ label: *HR Manager* is granted `hr:compensation`;
  *Staff* is not. Admin manages both in the Governance UI.

**Enforcement — the same single seam:** `spaces.DocReadPredicate` (already
composed by every retrieval arm and document read, conformance-tested) gains
one clause: *no unresolved label on the document that the requester's roles
lack.* Because Ask Brain retrieves through that predicate, a staff member
asking "what is Adaora's salary?" doesn't get a redacted answer — the
evidence never enters the context, and the trust layer returns its honest
refusal. **The proven G6/spaces demo pattern is the acceptance test (GV1):
same question, two employees, two different — both correct — outcomes, both
in the audit log.**

**Rules beyond read (the "set rules" part):** admins compose policies in
governance (already mandatory-enforcement): who can *share* labeled
documents, whether labeled content may leave via export/DSR, whether
coworkers/agents may read labels on the org's behalf (default: agents run
with the *requesting user's* access, never more — delegation cannot be a
privilege escalation), retention per label.

**Audit:** every allow/deny at the label layer writes an event
(H1.5 loud-writes discipline) — the admin can answer "who tried to read
compensation data this month?"

## Individuals vs organizations

| | Individual (org-of-one) | Organization |
|---|---|---|
| Signup | self-serve, social login (V0) | admin-created or SSO (existing OIDC/SCIM) |
| Spaces | private by default | commons + spaces + labels |
| Roles | owner only | admin-managed RBAC + label grants |
| Coworkers | personal agents | org agents, governed |
| Data | exportable, deletable (H5.5 DSR) | + compliance, audit, on-prem |

Same schema, same code paths — an individual is an org with one member and
no label grants. Upgrade to team = invite a second member; nothing migrates.

## What stays true at every layer

- Fail closed: no identity → commons only; no grant → no evidence.
- Provenance survives enforcement: a denial is logged, never silent.
- The pipeline stays org-scoped; *people* are filtered, ingestion is not.
- One predicate to audit: grep `DocReadPredicate` still enumerates the law.

## Build estimate & order (V1)

1. Migration: labels, document_labels, label_grants (+ RLS, same posture).
2. Predicate extension + conformance-test update. **Smallest possible diff.**
3. Governance UI: label CRUD, grant matrix, per-connector label rules.
4. Classifier suggestions → review queue (reuses P7 queue UI).
5. GV1 live proof + evidence doc.
