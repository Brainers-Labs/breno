package glm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"company-brain/api/internal/ai/providers"
)

const (
	defaultBaseURL = "https://open.bigmodel.cn/api/paas/v4"
	defaultModel   = "glm-4-flash"
	defaultTimeout = 60 * time.Second
	maxRetries     = 3
	baseBackoffMs  = 500
)

// Config holds provider-specific configuration for GLM.
type Config struct {
	APIKey  string
	BaseURL string
	Model   string
	Timeout time.Duration
}

// Provider implements providers.ModelProvider for ZhipuAI GLM.
type Provider struct {
	cfg    Config
	client *http.Client
}

// New creates a configured GLM provider.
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
	return &Provider{
		cfg:    cfg,
		client: &http.Client{Timeout: cfg.Timeout},
	}
}

func (p *Provider) Name() string {
	return p.cfg.Model
}

// chatRequest mirrors the OpenAI-compatible request format used by ZhipuAI.
type chatRequest struct {
	Model       string          `json:"model"`
	Messages    []chatMessage   `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
	ResponseFmt *responseFormat `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"` // "json_object"
}

type chatResponse struct {
	ID      string `json:"id"`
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

// Generate calls GLM with retry and exponential backoff, wrapped in one
// model-call span (provider + model + token usage + outcome).
func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	ctx, span := providers.StartGenerate(ctx, "glm", p.cfg.Model)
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

		// Only retry on transient failures; never retry on validation-type errors
		if isRetryable(err) {
			lastErr = err
			continue
		}
		return providers.GenerateResponse{}, err
	}
	return providers.GenerateResponse{}, fmt.Errorf("GLM provider failed after %d retries: %w", maxRetries, lastErr)
}

func (p *Provider) doGenerate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	body := chatRequest{
		Model: p.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: req.SystemPrompt},
			{Role: "user", Content: req.UserPrompt},
		},
		Temperature: req.Temperature,
	}
	if req.MaxTokens > 0 {
		body.MaxTokens = req.MaxTokens
	}
	if req.JSONMode {
		body.ResponseFmt = &responseFormat{Type: "json_object"}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to marshal GLM request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		p.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to build HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("GLM HTTP request failed: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode == http.StatusTooManyRequests {
		return providers.GenerateResponse{}, &RetryableError{Message: "rate limit exceeded", StatusCode: 429}
	}
	if httpResp.StatusCode >= 500 {
		return providers.GenerateResponse{}, &RetryableError{
			Message:    fmt.Sprintf("GLM server error %d: %s", httpResp.StatusCode, string(respBody)),
			StatusCode: httpResp.StatusCode,
		}
	}
	if httpResp.StatusCode != http.StatusOK {
		return providers.GenerateResponse{}, fmt.Errorf("GLM non-retryable error %d: %s", httpResp.StatusCode, string(respBody))
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("failed to parse GLM response: %w", err)
	}
	if len(chatResp.Choices) == 0 {
		return providers.GenerateResponse{}, fmt.Errorf("GLM returned no choices")
	}

	return providers.GenerateResponse{
		Content:      chatResp.Choices[0].Message.Content,
		PromptTokens: chatResp.Usage.PromptTokens,
		OutputTokens: chatResp.Usage.CompletionTokens,
		TotalTokens:  chatResp.Usage.TotalTokens,
		ModelUsed:    chatResp.Model,
		FinishReason: chatResp.Choices[0].FinishReason,
	}, nil
}

// Health verifies the API key is functional by sending a minimal probe.
func (p *Provider) Health(ctx context.Context) error {
	probe := providers.GenerateRequest{
		SystemPrompt: "You are a health check. Reply with exactly: {\"status\":\"ok\"}",
		UserPrompt:   "ping",
		MaxTokens:    10,
		JSONMode:     true,
	}
	_, err := p.doGenerate(ctx, probe)
	return err
}

// RetryableError marks errors that should trigger a retry attempt.
type RetryableError struct {
	Message    string
	StatusCode int
}

func (e *RetryableError) Error() string { return e.Message }

func isRetryable(err error) bool {
	if _, ok := err.(*RetryableError); ok {
		return true
	}
	return false
}
