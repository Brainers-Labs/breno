# Model Provider Specification

## Company Brain — Phase 2.7

---

## Provider Interface

```go
type ModelProvider interface {
    Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)
    Health(ctx context.Context) error
    Name() string
}
```

**No business logic calls any provider directly.** `AIPipelineService` holds a `ModelProvider` interface reference injected at startup. Swapping providers requires only a config change.

---

## GLM Provider (Current)

| Property | Value |
|---|---|
| Provider | ZhipuAI (智谱AI) |
| Model | `glm-4-flash` (default) |
| Endpoint | `https://open.bigmodel.cn/api/paas/v4/chat/completions` |
| Auth | `Authorization: Bearer <GLM_API_KEY>` |
| Protocol | OpenAI-compatible Chat Completions |
| JSON Mode | `response_format: {"type": "json_object"}` |
| Max Tokens | 1500 per call |
| Temperature | 0.1 (deterministic) |
| Timeout | 60 seconds |

---

## Adding a Future Provider

1. Create `internal/ai/providers/<name>/<name>.go`
2. Implement `ModelProvider` interface (3 methods)
3. Update `bootstrap.go` to select provider based on `cfg.AI.Provider`
4. No changes required to `AIPipelineService`, schema, confidence, or prompts

```go
// Example: OpenAI provider stub
package openai

type Provider struct { cfg Config; client *http.Client }

func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) { ... }
func (p *Provider) Health(ctx context.Context) error { ... }
func (p *Provider) Name() string { return "gpt-4o" }
```

---

## Configuration

```env
GLM_API_KEY=your-zhipuai-api-key
GLM_API_BASE=https://open.bigmodel.cn/api/paas/v4
GLM_MODEL_NAME=glm-4-flash
```

---

## Health Checks

`Provider.Health()` sends a minimal probe (`"ping"` with max_tokens=10) and returns:
- `nil` if the provider is reachable and the API key is valid
- `error` with the HTTP status code if authentication or connectivity fails

The health check is invoked during startup and is available via `/api/v1/health`.

---

## Rate Limiting & Retry

| Scenario | Behaviour |
|---|---|
| HTTP 429 (rate limit) | Retry with exponential backoff |
| HTTP 5xx (server error) | Retry with exponential backoff |
| HTTP 4xx non-429 | Non-retryable — return error immediately |
| Validation failure | Non-retryable — skip chunk, log warning |
| Network timeout | Retryable — `context.DeadlineExceeded` wrapped |

**Backoff formula**: `base_ms × 2^(attempt-1)` with base_ms = 500ms.
Max retries: 3. Max wait before final failure: ~3.5 seconds overhead.

---

## Timeout Strategy

| Timeout | Value | Scope |
|---|---|---|
| HTTP client timeout | 60s | Per LLM call |
| Request context timeout | 30s | Per HTTP request (API gateway middleware) |
| Worker job timeout | Not capped (MVP) | Whole pipeline per job |
