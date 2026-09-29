# Cyndra, Hermes and Mobile Strategy: Conversation Case Study

## Source

This document is a structured consolidation of the attached two-conversation transcript. The source covered a 13-minute Cyndra product demo analysis, comparison with Hermes/OpenClaw, enterprise architecture, and the subsequent decision about one-product architecture and mobile.

The source identified Cyndra navigation including Agents, Integrations, Routines, Workflows, Skills, Teach Cyndra, Knowledge, Artifacts, Brands, Team, Audit, Usage, Billing and Settings. fileciteturn2file0L9-L28

## 1. Strategic discovery

The discussion established three conceptual layers:

### Runtime layer

Hermes/OpenClaw-like systems provide:

- agent runtime
- tools
- skills
- memory
- browser automation
- code execution
- MCP
- subagents
- voice
- messaging
- scheduled execution
- security and sandboxing

### Enterprise product layer

Cyndra productizes enterprise execution through:

- agents
- integrations
- workflows
- approvals
- knowledge
- team management
- audit
- usage
- billing
- deployment

### Breno layer

The proposed Breno distinction is:

> Organizational intelligence + persistent context + voice + governed agent execution.

The source explicitly rejected building “Cyndra with a different UI” and proposed a Breno Context Engine, organizational memory, voice, governance and knowledge graph as the proprietary layer. fileciteturn2file0L1339-L1369

## 2. Cyndra feature analysis

### Agents

Required Breno model:

- identity
- purpose
- memory scope
- knowledge scope
- skills
- tools
- integrations
- channels
- permissions
- approval policy
- autonomy
- audit policy
- agent context profile

### Integrations

The discussion concluded that Breno should not manually build hundreds or thousands of connectors.

Recommended architecture:

`Breno → Integration Registry → Nango/MCP/native connectors → External systems`

### Routines

A routine should contain:

- trigger
- timezone
- schedule
- agent
- instructions
- input sources
- output destination
- approval requirement
- execution history

### Workflows

Recommended execution model:

`Trigger → Understand → Retrieve → Reason → Tools → Approval → Result → Audit`

A Breno workflow should additionally preserve a context checkpoint so the system can answer:

- What did we know when the workflow started?
- What changed while it was running?

### Skills

Breno skills should be living organizational procedures, not static prompts.

Suggested fields:

Purpose, Trigger, Required Context, Required Tools, Procedure, Decision Rules, Exceptions, Approval Points, Expected Output, Evidence Requirements, Version, Owner, Last Validated and Success Metrics.

### Teach Breno

The source identified Teach Cyndra as a major feature and proposed Teach Breno as a flagship capability:

`Human performs task → screen + voice → AI observes → procedure extraction → review → approval → reusable capability`

The goal is preservation of tacit organizational knowledge.

### Knowledge

The source recommended building Organizational Memory rather than another generic RAG database.

Core entities include:

Person, Team, Organization, Project, Customer, Decision, Policy, Process, Document, Conversation, Meeting, Task, Event, Workflow, Skill, Preference, Exception and Relationship.

### Audit

Audit fields should include:

Who, Agent, User, Time, Source, Tool, Action, Input, Decision, Approval, Result and Error.

### Usage

Usage should measure business outcomes, not only tokens or credits.

Potential metrics:

- workflows completed
- actions executed
- approvals
- exceptions
- processing volume
- estimated time recovered

### Security

The source identified:

- tenant isolation
- RBAC
- RLS
- scoped OAuth
- credential vault
- MCP permissions
- approval engine
- audit
- session management
- MFA
- encryption
- retention
- memory permissions
- deletion
- export

## 3. Competitive distinction

The source framed the internal distinction as:

**Cyndra:** AI employees that do the work.

**Breno:** Organizational intelligence that remembers the work, understands context and enables AI employees to act on it.

This is an internal strategic framing, not a claim that the competitors have only those capabilities.

## 4. Organizational Memory Graph

The source proposed a central organizational memory graph connecting:

- people
- teams
- projects
- decisions
- meetings
- conversations
- requirements
- code
- customers
- processes
- exceptions

This enables questions such as:

- Why did we make this decision?
- What changed?
- What happened last time?
- Who owns this?
- What is the current process?

## 5. Latest product decision

The source then moved away from separate Personal and Enterprise products.

The proposed scale model is:

**Solo:** Breno knows me.

**Team:** Breno knows our work.

**Organization:** Breno knows how the company operates.

The same intelligence and memory architecture powers all three.

## 6. Mobile decision

The conclusion was:

> Mobile is the human endpoint of Breno.

Web is the control plane.

Mobile is the live intelligence and action plane.

The mobile experience should be voice-first and optimized around:

- asking
- capturing
- remembering
- approving
- acting
- receiving briefings

A critical enterprise mobile use case is approval. An agent can request approval for a sensitive action, the user reviews it on the phone, and the action is authorized there.

## 7. Architectural conclusion

The final conceptual architecture is:

`BRENO AI`
→ `Persistent Context Engine`
→ `Organization + Agents + Memory`
→ `Action / Workflow`
→ `Web: Build & Control`
→ `Mobile: Live & Act`

## 8. Product principle

> One intelligence, many surfaces.

This principle should govern future web, iOS, desktop, messaging and API interfaces.
