# Session Management Specification

## Company Brain — Phase 2.10

---

## 1. Session Lifecycle & Tokens
- **Access Tokens**: Short-lived JWT access tokens (15-min expiry) containing User ID, Organization ID, Session ID, and active Role details.
- **Refresh Tokens**: Rotating cryptographically secure refresh tokens (7-day expiry) stored in the database.
- **Rotation Scheme**: When a client requests `/api/auth/refresh` with an active refresh token, the old session is flagged as `revoked_at` and a brand new refresh token is issued.

---

## 2. Device Tracking Metadata
Every session captures client-side metadata attributes stored inside the `sessions` table:
- `device_name`: Active device identifiers (user agent strings).
- `browser`: Resolves Chrome, Safari, Firefox, or Edge.
- `operating_system`: OS categories (Mac OS, Windows, Linux, Android, iOS).
- `ip_address` & `country`: Captures location parameters.
- `last_activity`: Tracked on every request to compute inactive session state timeouts.
