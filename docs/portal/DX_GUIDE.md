# Developer Experience & DX Guide

Welcome to the BrainersOS Enterprise Intelligence Platform Developer Portal!

## 1. SDK Installations

### Go SDK
```go
import "github.com/Brainers-Labs/breno/packages/sdk-go/client"
```

### TypeScript SDK
```typescript
import { Client } from "@brainers/sdk-ts";
```

---

## 2. API Authentication

Expose API key header signatures or JWT Authorization tokens:
```http
Authorization: Bearer <jwt-token>
```

---

## 3. Webhook Signatures

Every webhook payload includes the `X-Brainers-Signature` header computed as an HMAC-SHA256 hash using your client registration secret:
```python
signature = hmac.new(secret, payload_bytes, hashlib.sha256).hexdigest()
```
Validate this signature on receipt to ensure origin trust guarantees.
