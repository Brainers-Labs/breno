# Roadmap

The plan of record is [COMPANY_OS_SCOPE.md](product/COMPANY_OS_SCOPE.md). This
page is the short, public-facing sequence.

## Now — C0: the governed employee runtime

- Durable sessions, events and jobs.
- Coding employee on OpenCode: launch, stream, cancel, PR-only.
- Approvals bridge: the employee pauses, the Inbox decides.
- Server-side memory; local devices cache only.

**Done when:** a real coding task runs end to end, pauses for approval, opens a
PR, and never merges.

## Next — C1: the company model

- HR directory and CRM as the first systems of record.
- Canonical people, customers, projects and decisions.
- The org chart and reporting lines.

**Done when:** a new employee can ask who owns an account and get a cited answer
from the directory and CRM.

## C2: the workforce

- Versioned employee definitions, skills and tool ceilings.
- Routines and workflow templates.
- Budgets, quotas and per-agent model routing.

**Done when:** an employee definition can be installed, versioned, paused and
audited without a deploy.

## C3: actions and connectors

- Write-back actions with risk classes and approvals.
- Connector catalog: Microsoft, Google, Salesforce, Slack, GitHub, Zoom.
- Event triggers and outbound webhooks.

**Done when:** a governed action writes to a real system and every step is in
the audit trail.

## C4: surfaces

- Artifacts, brands, business brains, commitments.
- Voice (LiveKit/Pipecat), mobile capture, browser extension.
- Team and workspace administration.

**Done when:** every surface in the scope document is reachable behind its
`company_os` gate and has a passing acceptance criterion.

## C5: scale and trust

- Multi-region deployment, backup/restore drills, SLOs.
- SSO/SCIM, audit export, DSR automation.
- Pricing: coins, seats, custom deployment, agent-count dimension.

**Done when:** a customer can be onboarded, audited and offboarded without an
engineer in the loop.

## What is deliberately not next

- A general chatbot.
- Autonomous money/HR/contract actions without two humans.
- A runtime that owns company identity or memory.
