# Personal data breach response procedure

Status: **draft, awaiting owner sign-off.** Roles below are placeholders until named.

A personal data breach is a breach of security leading to the accidental or unlawful destruction, loss, alteration,
unauthorised disclosure of, or access to, personal data. The NDPA requires the controller to notify the Nigeria Data
Protection Commission **within 72 hours of becoming aware** of a breach likely to result in a risk to people's rights
and freedoms, and to tell affected people without undue delay where the risk is high. A processor tells the
controller without delay. (Counsel to confirm the exact wording and the Commission's notification form.)

## Roles

| Role | Holder | Does |
|---|---|---|
| Incident lead | [NAME / TITLE] | Owns the response, keeps the log, decides severity |
| Technical lead | [NAME] | Contains, investigates, preserves evidence |
| Data Protection Officer or privacy owner | [NAME or contact@breno.ng] | Decides whether the NDPC and individuals are notified; files the notice |
| Communications | [NAME] | Writes customer messages; no one else speaks externally |
| Deputy for each | [NAMES] | Covers absence |

## The clock

Hour 0 is when **anyone at Breno becomes aware** that a breach has probably happened, not when it is confirmed.
Write the time down.

| By | Step |
|---|---|
| Hour 0 | Report to the incident lead (contact@breno.ng or [PHONE]). Open the incident log. |
| Hour 1 | **Contain.** Revoke exposed credentials and API tokens, rotate secrets (`docs/runbooks/key-rotation.md`), block the access path, take affected sessions down. Do not delete evidence. |
| Hour 4 | **Assess.** What data, whose, how many, how it was exposed, whether it was encrypted or hashed, whether it is still exposed. Classify: no risk, risk, high risk. |
| Hour 24 | Decide on notification. Record the decision and the reason, including a decision *not* to notify. |
| Hour 72 (latest) | **Notify the NDPC** if there is a risk, with what is known so far. An incomplete notice on time is better than a complete one late; follow up. |
| Without undue delay | **Tell affected people** where the risk is high. Say what happened, what data, what to do, and who to contact. |
| After | Fix the cause, restore, review within 14 days, update the record of processing and this procedure. |

## What the notice to the NDPC contains

The nature of the breach and the categories and approximate number of people and records affected; the contact
point; the likely consequences; the measures taken or proposed; and, if given in stages, when the rest will follow.
Use the form on the Commission's website at the time. Keep a copy.

## Where evidence is

Audit log (append-only, migration 101: the table rejects updates and deletes), API request logs with trace ids,
sign-in events and sessions, the deploy and CI history, and backups (`docs/runbooks/restore.md`). A legal hold
pauses scheduled purges of workspace data.

## Customers and workspaces

When the operator is a processor for a customer's workspace, tell that customer's administrator without delay and give
them what they need to meet their own deadline.

## Log every incident, even near misses

Date and time aware, who reported, what happened, data and people affected, decision on notification and why,
actions with times, closure date. Keep for at least [RETENTION, e.g. 6 years; counsel to confirm].

## Rehearse

Run one tabletop exercise a year with a made-up leaked token and time how long steps 1 to 3 take.

Sign-off: [NAME, ROLE, DATE]
