# Breno Agents and Governance

## 1. Agent model

```text
Agent
├── Identity
├── Purpose
├── Instructions
├── Context Scope
├── Memory Scope
├── Knowledge Scope
├── Skills
├── Tools
├── Integrations
├── Channels
├── Permissions
├── Approval Policy
├── Autonomy Level
└── Audit Policy
```

## 2. Agent Context Profile

Every agent should understand:

- organization
- team
- role
- current objectives
- important decisions
- normal processes
- exceptions
- restricted actions
- relevant people
- current systems

## 3. Autonomy

`OBSERVE → SUGGEST → PREPARE → ASK → EXECUTE`

### Observe

Read information and report.

### Suggest

Recommend an action.

### Prepare

Create a draft or proposed change.

### Ask

Request explicit approval.

### Execute

Perform an authorized action.

## 4. Risk levels

### Low

Examples:

- summarize
- retrieve
- classify
- prepare internal notes

### Medium

Examples:

- draft external communication
- create non-sensitive records
- modify low-risk project data

### High

Examples:

- financial transactions
- sending sensitive external communication
- changing production configuration
- deleting records

### Critical

Examples:

- destructive infrastructure operations
- privileged identity changes
- physical systems

Critical operations require deterministic controls and explicit policy enforcement.

## 5. Policy principle

> The model proposes. Policy authorizes. Systems execute.

Never allow an LLM response alone to authorize an action.

## 6. Tool Broker

The Tool Broker determines:

- relevant tool
- allowed operation
- user authority
- agent authority
- sensitivity
- risk
- idempotency
- approval requirement
- audit requirements

## 7. Approval object

```json
{
  "action": "send_email",
  "risk": "medium",
  "agent_id": "agent_123",
  "requested_by": "system",
  "reason": "Customer response prepared",
  "evidence": [],
  "expires_at": "2026-09-20T18:00:00Z"
}
```

## 8. Agent memory

Agents should not own the canonical organization memory.

They consume scoped context from Breno.

This prevents organizational knowledge from becoming trapped in a single agent.

## 9. Agent evaluation

Evaluate:

- task success
- evidence correctness
- policy compliance
- tool selection
- unnecessary actions
- hallucination
- latency
- cost
- human override rate

## 10. Human override

Every high-impact workflow should provide:

- stop
- pause
- reject
- retry
- edit
- approve

The system should make intervention easy.
