# Breno AI Product Strategy

## 1. Product definition

**Breno AI is a persistent, governed intelligence layer that helps people and organizations preserve context, understand what matters, and act through authorized tools.**

It is not positioned as another chatbot, enterprise search box, note-taking application, or generic workflow builder.

## 2. One product, three scales

### Solo

Breno knows the individual.

Capabilities include personal context, commitments, preferences, projects, conversations and approved actions.

### Team

Inviting collaborators unlocks shared context.

Capabilities include team memory, shared agents, permissions, shared workflows, team knowledge and approvals.

### Organization

As the organization grows, Breno becomes a permission-aware model of how the organization operates.

Capabilities include organizational memory, decision history, process knowledge, agent governance, auditability and enterprise controls.

The underlying architecture remains the same.

## 3. Why this structure matters

Separate Personal and Enterprise products would create duplicated identity, memory, integrations, permissions and agent infrastructure.

Instead:

`User → Workspace → Teams → Organization`

The same user can belong to multiple contexts.

## 4. Product promise

> **Intelligence that stays with you.**

Supporting explanation:

Breno preserves what matters, keeps context connected across tools, and makes that context available when people or agents need to act.

## 5. Core differentiation

Do not compete primarily on:

- number of integrations
- number of agents
- number of workflows
- model size
- generic chatbot quality

The strategic differentiation is **context continuity**.

Context continuity means:

- memory
- relationships
- decisions
- processes
- preferences
- history
- provenance
- permissions
- portability

## 6. The Context Engine

The proprietary core should answer:

> What does this user or agent need to know right now?

It should compile a bounded context package from authorized information instead of dumping an entire memory store into a model.

Example:

`Task`
→ `Authorized knowledge`
→ `Relevant relationships`
→ `Current state`
→ `Historical context`
→ `Policies`
→ `Evidence`
→ `Agent`

## 7. Trust model

The model proposes. Policy authorizes. Systems execute.

Autonomy ladder:

`OBSERVE → SUGGEST → PREPARE → ASK → EXECUTE`

Every execution must have:

- identity
- permission
- tool scope
- risk classification
- approval state
- audit event
- result

## 8. Mobile role

Mobile is not the Personal product.

Mobile is the **human endpoint of Breno**.

### Mobile should optimize for

- voice
- quick capture
- memory capture
- asking
- approvals
- briefings
- notifications
- quick actions
- camera/image capture
- meeting capture
- personal context
- team updates

### Mobile should not optimize for

- complex administration
- large integration configuration
- deep RBAC editing
- billing administration
- full workflow design

### Web is the control plane

Web owns:

Organization, Agents, Knowledge, Memory, Integrations, Skills, Teach Breno, Workflows, Routines, Team, Permissions, Approvals, Audit, Analytics and Settings.

### Mobile is the intelligence plane

Mobile owns:

Voice, Chat, Capture, Memory, Briefings, Notifications, Approvals, Tasks, Quick Actions, Files, Meeting Capture and Agent Conversations.

## 9. Flagship experiences

### Why does Breno know this?

Every important answer can expose:

- source
- author
- date
- confidence
- verification state
- related decision
- related meeting
- current validity

### What changed?

Breno should answer temporal questions by comparing states over time.

### Teach Breno

A person records a process with screen and voice. Breno extracts:

- steps
- tools
- inputs
- outputs
- decision rules
- exceptions
- approvals

The person reviews and approves the resulting skill or workflow.

### Memory inheritance

A user receives the context they are authorized to inherit from:

`Organization + Team + Project + Personal`

while restricted domains remain inaccessible.

## 10. North-star concept

`Memory → Context → Agents → Workflows → Outcomes`

The product should make organizational intelligence increasingly useful without making the organization dependent on one model or one agent framework.
