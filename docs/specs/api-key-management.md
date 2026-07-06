# API Key Management Specification

## Company Brain — Phase 2.10

---

## 1. Key Generation Format
To optimize diagnostic searches, all keys are formatted using environment-aware prefixes:
- `cb_live_xxxxxxxxx` (Production live integration keys)
- `cb_test_xxxxxxxxx` (Sandbox local integration keys)

---

## 2. Hashing and Storage
Raw secret values are NEVER stored in the database.
- Key prefixes are stored in clear text for fast identifier categorization.
- Key hashes are stored using standard SHA-256 algorithms.
- Keys are masked before display in client administration panels (e.g. `cb_live_•••••••••1234`).
- Tracked parameters: `created_at`, `last_used`, `expires_at`, and `deleted_at` (soft-deletes).
