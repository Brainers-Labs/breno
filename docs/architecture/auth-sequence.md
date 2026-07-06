# Authentication & Verification Sequence

## Company Brain — Phase 2.10

---

## 1. Sequence Flow
Below is the sequence flow for user authentication and request validation:

```mermaid
sequenceDiagram
    autonumber
    actor Client as Client App
    participant GW as API Gateway / Router
    participant AM as Auth Middleware
    participant RL as Rate Limiter
    participant DB as Postgres Database
    participant RD as Redis Cache

    Client->>GW: Request (with Bearer Token)
    GW->>AM: Intercept request
    AM->>DB: Query user & session details
    DB-->>AM: Return active session data
    AM->>RL: Run rate limits checks
    RL->>RD: Increment token bucket value
    RD-->>RL: Return active count
    RL-->>GW: Limits OK
    GW->>Client: Return 200 OK Response
```
