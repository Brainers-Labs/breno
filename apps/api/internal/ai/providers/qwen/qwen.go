// Package qwen implements the ModelProvider interface against Alibaba Cloud's
// Qwen models via the DashScope OpenAI-compatible API. It is the platform's
// primary generation + extraction backend. Enabled when QWEN_API_KEY is set.
package qwen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"company-brain/api/internal/ai/providers"
)

const (
	// DashScope international (Singapore) compatible-mode endpoint. Override
	// via QWEN_API_BASE for the China (dashscope.aliyuncs.com) region.
	defaultBaseURL = "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"
	defaultModel   = "qwen-plus"
	defaultTimeout = 60 * time.Second
	maxRetries     = 3
	baseBackoffMs  = 500
)

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
	Timeout time.Duration
}

type Provider struct {
	mu     sync.RWMutex
	cfg    Config
	client *http.Client
}

func New(cfg Config) *Provider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Provider{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout}}
}

func (p *Provider) Name() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.cfg.Model
}

// apiKey / baseURL / model read the live config under a read lock so a runtime
// credential update (SetCredentials, from the Settings AI panel) is picked up
// by in-flight and subsequent calls without a restart.
func (p *Provider) apiKey() string  { p.mu.RLock(); defer p.mu.RUnlock(); return p.cfg.APIKey }
func (p *Provider) baseURL() string { p.mu.RLock(); defer p.mu.RUnlock(); return p.cfg.BaseURL }
func (p *Provider) model() string   { p.mu.RLock(); defer p.mu.RUnlock(); return p.cfg.Model }

// SetCredentials swaps the API key (and optionally the base URL / model) at
// runtime. Empty fields are left unchanged, so callers can update just the key.
func (p *Provider) SetCredentials(apiKey, baseURL, model string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if apiKey != "" {
		p.cfg.APIKey = apiKey
	}
	if baseURL != "" {
		p.cfg.BaseURL = baseURL
	}
	if model != "" {
		p.cfg.Model = model
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"` // "json_object"
}

type chatRequest struct {
	Model       string          `json:"model"`
	Messages    []chatMessage   `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
	ResponseFmt *responseFormat `json:"response_format,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
	// ReasoningEffort keeps Gemini's hidden thinking short (see providers/reasoning.go).
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// Generate calls Qwen with retry and exponential backoff, wrapped in one
// model-call span (provider + model + token usage + outcome).
func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	ctx, span := providers.StartGenerate(ctx, "qwen", p.model())
	resp, err := p.generate(ctx, req)
	providers.EndGenerate(span, resp, err)
	return resp, err
}

func (p *Provider) generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(float64(baseBackoffMs)*math.Pow(2, float64(attempt-1))) * time.Millisecond
			select {
			case <-ctx.Done():
				return providers.GenerateResponse{}, ctx.Err()
			case <-time.After(backoff):
			}
		}
		resp, err := p.doGenerate(ctx, req)
		if err == nil {
			return resp, nil
		}
		if isRetryable(err) {
			lastErr = err
			continue
		}
		return providers.GenerateResponse{}, err
	}
	return providers.GenerateResponse{}, fmt.Errorf("qwen provider failed after %d retries: %w", maxRetries, lastErr)
}

func (p *Provider) buildBody(req providers.GenerateRequest, stream bool) chatRequest {
	body := chatRequest{
		Model: p.model(),
		Messages: []chatMessage{
			{Role: "system", Content: req.SystemPrompt},
			{Role: "user", Content: req.UserPrompt},
		},
		Temperature: req.Temperature,
		Stream:      stream,
	}
	if req.MaxTokens > 0 {
		body.MaxTokens = req.MaxTokens
	}
	if req.JSONMode {
		body.ResponseFmt = &responseFormat{Type: "json_object"}
	}
	if providers.IsGeminiBase(p.baseURL()) {
		body.ReasoningEffort = providers.GeminiReasoningEffort()
	}
	return body
}

func (p *Provider) doGenerate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	payload, err := json.Marshal(p.buildBody(req, false))
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to marshal qwen request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to build HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey())

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("qwen HTTP request failed: %w", err)
	}
	defer httpResp.Body.Close()
	respBody, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode == http.StatusTooManyRequests {
		return providers.GenerateResponse{}, &RetryableError{Message: "rate limit exceeded", StatusCode: 429}
	}
	if httpResp.StatusCode >= 500 {
		return providers.GenerateResponse{}, &RetryableError{Message: fmt.Sprintf("qwen server error %d: %s", httpResp.StatusCode, string(respBody)), StatusCode: httpResp.StatusCode}
	}
	if httpResp.StatusCode != http.StatusOK {
		return providers.GenerateResponse{}, fmt.Errorf("qwen non-retryable error %d: %s", httpResp.StatusCode, string(respBody))
	}

	var cr chatResponse
	if err := json.Unmarshal(respBody, &cr); err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to parse qwen response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return providers.GenerateResponse{}, fmt.Errorf("qwen returned no choices")
	}
	return providers.GenerateResponse{
		Content:      cr.Choices[0].Message.Content,
		PromptTokens: cr.Usage.PromptTokens,
		OutputTokens: cr.Usage.CompletionTokens,
		TotalTokens:  cr.Usage.TotalTokens,
		ModelUsed:    cr.Model,
		FinishReason: cr.Choices[0].FinishReason,
	}, nil
}

// GenerateStream implements providers.StreamingProvider over the OpenAI SSE
// format (data: {choices:[{delta:{content}}]} … data: [DONE]).
func (p *Provider) GenerateStream(ctx context.Context, req providers.GenerateRequest) (<-chan providers.StreamChunk, error) {
	payload, err := json.Marshal(p.buildBody(req, true))
	if err != nil {
		return nil, fmt.Errorf("qwen: marshal stream request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey())
	httpReq.Header.Set("Accept", "text/event-stream")

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("qwen: stream request failed: %w", err)
	}
	if httpResp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(httpResp.Body)
		httpResp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		return nil, fmt.Errorf("qwen: stream status %d: %s", httpResp.StatusCode, string(b))
	}

	ch := make(chan providers.StreamChunk, 16)
	go func() {
		defer close(ch)
		defer httpResp.Body.Close()
		var full strings.Builder
		resp := providers.GenerateResponse{ModelUsed: p.model()}

		scanner := bufio.NewScanner(httpResp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}
			var evt struct {
				Model   string `json:"model"`
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
				Usage *struct {
					PromptTokens     int `json:"prompt_tokens"`
					CompletionTokens int `json:"completion_tokens"`
					TotalTokens      int `json:"total_tokens"`
				} `json:"usage"`
			}
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			if evt.Model != "" {
				resp.ModelUsed = evt.Model
			}
			if evt.Usage != nil {
				resp.PromptTokens = evt.Usage.PromptTokens
				resp.OutputTokens = evt.Usage.CompletionTokens
				resp.TotalTokens = evt.Usage.TotalTokens
			}
			for _, c := range evt.Choices {
				if c.FinishReason != "" {
					resp.FinishReason = c.FinishReason
				}
				if c.Delta.Content != "" {
					full.WriteString(c.Delta.Content)
					select {
					case ch <- providers.StreamChunk{Text: c.Delta.Content}:
					case <-ctx.Done():
						ch <- providers.StreamChunk{Done: true, Err: ctx.Err()}
						return
					}
				}
			}
		}
		if err := scanner.Err(); err != nil {
			ch <- providers.StreamChunk{Done: true, Err: fmt.Errorf("qwen: stream read: %w", err)}
			return
		}
		resp.Content = full.String()
		if resp.TotalTokens == 0 {
			resp.TotalTokens = resp.PromptTokens + resp.OutputTokens
		}
		ch <- providers.StreamChunk{Done: true, Response: resp}
	}()
	return ch, nil
}

func (p *Provider) Health(ctx context.Context) error {
	if p.apiKey() == "" {
		return fmt.Errorf("qwen: no API key configured")
	}
	_, err := p.doGenerate(ctx, providers.GenerateRequest{
		SystemPrompt: "You are a health check. Reply with exactly: {\"status\":\"ok\"}",
		UserPrompt:   "ping",
		MaxTokens:    10,
		JSONMode:     true,
	})
	return err
}

// RetryableError marks errors that should trigger a retry attempt.
type RetryableError struct {
	Message    string
	StatusCode int
}

func (e *RetryableError) Error() string { return e.Message }

func isRetryable(err error) bool {
	_, ok := err.(*RetryableError)
	return ok
}
