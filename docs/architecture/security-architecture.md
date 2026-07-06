# Security Architecture Spec

## Company Brain — Phase 2.10

---

## 1. Authentication Layer
All endpoints require authentication (except `/auth/login`, `/auth/refresh`, and health indicators). Middlewares check:
- **Bearer Tokens**: Validated JWT tokens containing organization mappings.
- **API Keys**: Extracted and verified using secure SHA-256 hashes against stored service keys.

---

## 2. Hardened Middlewares
- **RateLimiter**: Implements Redis-based token buckets across three levels (IP, User, and Organization).
- **SecurityHeaders**: Hardened with CSP, HSTS (`max-age=31536000`), X-Frame-Options (`DENY`), and Referrer Policy limits.
