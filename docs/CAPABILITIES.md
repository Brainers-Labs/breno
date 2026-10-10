# Capability Matrix

> **Scope note.** This matrix is not the product roadmap. It is the set of capabilities
> proven by a named test. For what the product does and how far along each feature is, see
> [`mvp/feature-inventory-and-milestones.md`](mvp/feature-inventory-and-milestones.md); for
> the engineering rules, [`ENGINEERING_PRINCIPLES.md`](ENGINEERING_PRINCIPLES.md).
>
> Rows here stay valid whether or not a surface is currently visible: **hidden surfaces are
> still tested and still belong in this table** (`AGENTS.md` §2 — hidden, not deleted).

Every production capability below is backed by a test. `scripts/docs-lint.sh`
(run in CI) parses the **Test** column and fails the build if any referenced
test file or function no longer exists — so this table cannot drift from the
code. Each **Test** cell references a Go test as `‹path›::‹TestName›`, e.g.
the RLS row below.

Integration tests (marked ⓘ) are gated on `TEST_PG_DSN` and run against a real
Postgres in CI; unit tests run everywhere.

## Security & tenancy

| Capability | Code | Test |
|-----------|------|------|
| Postgres RLS isolates tenants even without an app-layer filter | `migrations/postgres/023_row_level_security.sql` | `apps/api/internal/integration/rls_integration_test.go::TestRLS_IsolatesTenantsWithoutAppFilter` ⓘ |
| Grounding audit + trust scoring detect ungrounded claims | `apps/api/internal/trust/engine.go` | `apps/api/internal/trust/engine_test.go::TestTrustEngine_GroundingAuditAndAlerts` |
| GDPR export + erasure (anonymize PII, keep forensics) | `apps/api/internal/compliance/dsr.go` | `apps/api/internal/integration/compliance_integration_test.go::TestGDPR_ExportAndErase` ⓘ |
| Idempotency keys are safe without Redis (pass-through) | `apps/api/internal/middleware/idempotency.go` | `apps/api/internal/middleware/idempotency_test.go::TestIdempotency_PassthroughWithoutRedis` |

## Reliability

| Capability | Code | Test |
|-----------|------|------|
| Committed events deliver exactly once via the outbox | `apps/api/internal/outbox` | `apps/api/internal/integration/outbox_integration_test.go::TestOutbox_CommittedEventsDeliverExactlyOnce` ⓘ |
| Failed deliveries are retained for retry, not dropped | `apps/api/internal/outbox` | `apps/api/internal/integration/outbox_integration_test.go::TestOutbox_FailedDeliveryRetains` ⓘ |
| Distributed tracing emits nested spans across the RAG path | `apps/api/internal/observability/tracing/tracing.go` | `apps/api/internal/observability/tracing/tracing_test.go::TestStart_EmitsNestedSpans` |

## Plugins & MCP

| Capability | Code | Test |
|-----------|------|------|
| WASM plugins run with no host authority | `apps/api/internal/plugin/sandbox/wasm.go` | `apps/api/internal/plugin/sandbox/wasm_test.go::TestWASM_ExecutesWithNoHostAuthority` |
| Runaway plugins are bounded (deadline enforced) | `apps/api/internal/plugin/sandbox/wasm.go` | `apps/api/internal/plugin/sandbox/wasm_test.go::TestWASM_InfiniteLoopIsBounded` |
| MCP initialize envelope is JSON-RPC 2.0 conformant | `apps/api/internal/interfaces/mcp/server` | `apps/api/internal/interfaces/mcp/server/conformance_test.go::TestConformance_InitializeEnvelope` |
| MCP unknown method returns method-not-found | `apps/api/internal/interfaces/mcp/server` | `apps/api/internal/interfaces/mcp/server/conformance_test.go::TestConformance_UnknownMethodReturnsMethodNotFound` |

## API contract & delivery

| Capability | Code | Test |
|-----------|------|------|
| OpenAPI spec is valid | `docs/openapi.yaml` | `apps/api/internal/apidocs/openapi_test.go::TestOpenAPI_IsValid` |
| No route group ships undocumented (drift gate) | `apps/api/internal/apidocs` | `apps/api/internal/apidocs/openapi_test.go::TestOpenAPI_NoUndocumentedRouteGroups` |
| Feature flags fail closed for unknown flags | `apps/api/internal/featureflags/featureflags.go` | `apps/api/internal/featureflags/featureflags_test.go::TestIsEnabled_UnknownFlagFailsClosed` |
| Feature-flag rollout is deterministic and bounded | `apps/api/internal/featureflags/featureflags.go` | `apps/api/internal/featureflags/featureflags_test.go::TestRollout_DeterministicAndBounded` |

---

_To add a capability: add a row whose Test cell points at a real Go test using
the `‹path›::‹TestName›` form. CI (`scripts/docs-lint.sh`) enforces that the
reference resolves._
