# Breno Voice, Web and Mobile Architecture

## 1. One intelligence, many surfaces

```mermaid
flowchart TD
    B[One Breno Intelligence]
    B --> WEB[Web Control Plane]
    B --> IOS[iOS Human Endpoint]
    B --> MSG[Messaging / Future Channels]
    B --> API[Developer API]
```

## 2. Web

The web application is the control plane.

Primary areas:

- Home
- Organization
- Agents
- Knowledge
- Memory
- Integrations
- Skills
- Teach Breno
- Workflows
- Routines
- Team
- Permissions
- Approvals
- Audit
- Analytics
- Settings

## 3. Mobile

The iOS application is the human endpoint.

Primary experience:

### Home

- greeting
- voice entry
- attention items
- approvals
- important updates
- recent context

### Ask

Voice-first conversational interface.

### Capture

- voice note
- memory
- photo
- screenshot
- file
- meeting note

### Attention

- approvals
- exceptions
- important changes
- workflow results

### Activity

- agent activity
- actions
- updates

## 4. Mobile killer loop

`Hear something → Capture → Breno remembers → Retrieve later → Act`

Example:

“Remember this. Ahmed agreed that the API deadline is October 12.”

Later:

“What did Ahmed agree to?”

## 5. Approval loop

```text
Agent reaches sensitive action
        ↓
Policy evaluates
        ↓
Approval required
        ↓
Push notification
        ↓
Review evidence
        ↓
Approve / Reject
        ↓
Tool execution
        ↓
Audit event
```

## 6. Voice architecture

```text
Microphone
   ↓
LiveKit / WebRTC
   ↓
Realtime Voice Session
   ↓
STT / Realtime Model
   ↓
Breno Context Engine
   ↓
Agent / Tool Broker
   ↓
Result
   ↓
TTS / Realtime Audio
```

LiveKit should be the transport and realtime agent layer. Speech and model providers should remain replaceable.

## 7. Voice commands

Examples:

- “What changed today?”
- “What needs my attention?”
- “Remember this.”
- “What did we decide about pricing?”
- “Prepare a response.”
- “Show me the evidence.”
- “Approve this.”

## 8. Enterprise voice

Voice must respect:

- workspace
- user identity
- permissions
- sensitivity
- approval rules

A voice command is not an authorization bypass.

## 9. iOS technology

Use:

- Swift
- SwiftUI
- async/await
- native audio APIs
- secure storage
- push notifications
- Face ID / device authentication
- LiveKit client

## 10. Product rule

Never force a user to navigate the enterprise control plane when a simple question or voice action can safely accomplish the task.
