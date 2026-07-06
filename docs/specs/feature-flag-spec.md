# Feature Flag Specification

## Company Brain — Phase 2.10

---

## 1. Scope Classifications
Feature flags toggle experimental or tier-based capabilities across two levels:
- **Global**: Applied across all organizations (e.g. `experimental-models`).
- **Organization-Specific**: Mapped to a single organization (e.g. `graph-explorer` or `semantic-search`).

---

## 2. DB Schema & Caching
- **`feature_flags` Table**: Maps keys to enabled states, organization scopes, and details.
- **Redis Integration**: To minimize database query noise, active feature flag states are cached in Redis under `flags:org:{orgID}` with 5-minute TTL expirations.
