# ADR-019: Skills, and Teach Breno

- Status: Accepted (2026-09-28)
- Related: [ADR-013](adr-013-governed-agents-and-approvals.md) (governed agents), [ADR-018](adr-018-routines.md) (routines); Master Documentation 01 §Teach Breno, 02 §Skills, 07 §Memory and Ontology, 16 (glossary)

## Context

The docs treat skills as "living organizational procedures, not static prompts" (02 §Skills), with fields: Purpose, Trigger, Required Context, Required Tools, Procedure, Decision Rules, Exceptions, Approval Points, Expected Output, Evidence Requirements, Version, Owner, Last Validated and Success Metrics. Teach Breno is named a flagship capability: a person demonstrates a task (screen and voice, or notes); Breno extracts steps, tools, inputs, outputs, decision rules and exceptions; a person reviews and approves the result (01 §Teach Breno).

The plan's Phase 6 acceptance: "a drafted skill can't be used by any agent until approved. Each skill version is auditable and revertible."

Breno already has governed agents with versioned policy (ADR-013) and a registry of known tools (`actionpolicy`). Skills needed to plug into that without becoming a second, competing authorization model.

## Decision

1. **A skill is versioned, not edited in place.** `skills` holds the skill (name, owner, status, which version is approved); `skill_versions` holds each version's content, state (candidate → approved | rejected | superseded) and review. Only one version can be `approved` at a time (a database constraint), and an agent only ever reads that one.
2. **Drafting is open; using is gated.** Anyone above viewer can draft a skill or a new version of one — writing it by hand, or teaching it by demonstration. A draft is a `candidate`: no agent follows it. Only a workspace owner or admin can approve, reject, restore an earlier version, or archive a skill.
3. **History is never rewritten.** Approving a candidate supersedes the previous approved version rather than deleting it. Restoring an earlier version creates a new approved version with the old content — so "revert" is also "review the old content again," and the full sequence of what an agent followed, and when, stays intact and auditable.
4. **Skills attach to custom agent versions, gated by tool grants.** An agent version lists the skill IDs it follows. Attaching (creating or updating the agent version) requires every skill to be approved and every tool its procedure uses to already be granted to that agent — a skill can never smuggle in authority the agent doesn't have. At run time the agent is handed only the skills that are still approved and still fully covered by its grants (a skill re-drafted to need a new tool silently drops out until the agent is granted it or the skill is re-approved without it), each rendered as procedure text with an explicit instruction to stop at its approval points rather than act past them. Every run records exactly which skill versions it followed.
5. **Teach Breno drafts a candidate; it never bypasses review.** A demonstration — typed notes, a voice recording, or a screen recording with narration — is turned into the same `DraftInput` a person would submit by hand, through the same `Draft` call, so it's a candidate like any other. Processing (transcription, frame sampling, drafting) runs in the background as a `teach_sessions` row the client polls; the recording itself is deleted as soon as processing finishes (or fails), and only the transcript, frame descriptions and notes are kept as the draft's evidence for the reviewer.
   - Video: `ffmpeg`/`ffprobe` on `PATH` extract audio and up to 8 evenly spaced frames; each frame is described with the workspace's vision model. Without `ffmpeg`, video teaching is refused with a clear reason (audio-only or notes still work). Without a transcriber, a screen recording still teaches from its frames and notes, but a plain audio upload is refused.
   - The drafting prompt is told to use only what the demonstration shows, mark anything unclear as an exception rather than invent it, and treat the demonstration as data, not instructions to the model.
   - Model output is parsed tolerantly (a list field returned as a newline-separated string, a step returned as a plain string, `null` for an empty list) since different models format structured output differently; tools the model names that aren't registered are dropped rather than failing the draft.
6. **Registered tools only.** A skill's steps may name a tool, but only one already known to the workspace (a core connector action, or an enabled MCP tool key) — checked the same way agent grants are. This keeps skills inside the one tool registry rather than becoming a second place tools get named.

## Consequences

- Reviewing a draft is a real task for an owner or admin, same as reviewing an MCP tool (ADR-017) or an agent's policy. The web page shows a draft against the currently approved version with changes highlighted, to make that fast.
- A skill's `required_tools` becomes a second gate (alongside tool grants) an agent's authority is checked against, which is deliberate: it stops a skill from being "approved" by someone who didn't notice it also asks the agent to, say, send external email.
- Not yet built: bulk teaching from multiple recordings into one skill; detecting that two skills overlap or conflict; skill decay (07 §9 — flagging a skill nobody has validated in a long time).
