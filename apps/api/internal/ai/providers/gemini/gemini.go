// Package gemini implements the ModelProvider interface against Google's
// Gemini API, giving the platform a fourth independent text-generation
// backend (PE audit item 8: "Model selection"). Uses Gemini's OpenAI-
// compatible endpoint (https://ai.google.dev/gemini-api/docs/openai) rather
// than its native REST schema, so the wire format matches the openai
// package exactly — two providers, not two request/response shapes to
// maintain. Enabled when GEMINI_API_KEY is set.
package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/ai/providers"
)

const (
	defaultBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	defaultModel   = "gemini-3.1-flash-lite" // gemini-2.5-flash is closed to new accounts; override with GEMINI_MODEL
)

const (
	// maxAttempts counts the first try: a rate-limited or briefly unavailable
	// call is retried up to three more times before the error is returned (and
	// the routing provider moves to its fallback model).
	maxAttempts = 4
	baseBackoff = 1 * time.Second
	maxBackoff  = 20 * time.Second
)

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
}

type Provider struct {
	cfg    Config
	client *http.Client
	// sleep waits between attempts; tests replace it so they need no real time.
	sleep func(ctx context.Context, d time.Duration) error
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryableStatus reports the statuses that mean "try again shortly": the
// request was fine, the service was not (rate limit, overloaded, gateway).
func retryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryDelay is how long to wait before attempt n+1 (n starts at 1): the
// server's Retry-After when it sent one, otherwise exponential backoff, plus
// up to 25% jitter so parallel callers do not retry in lockstep. Capped.
func retryDelay(n int, retryAfter string) time.Duration {
	d := baseBackoff << (n - 1)
	if secs, err := strconv.Atoi(retryAfter); err == nil && secs > 0 {
		if hinted := time.Duration(secs) * time.Second; hinted > d {
			d = hinted
		}
	}
	if d > maxBackoff {
		d = maxBackoff
	}
	return d + time.Duration(rand.Int63n(int64(d)/4+1)) // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
}

func New(cfg Config) *Provider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	return &Provider{cfg: cfg, client: &http.Client{Timeout: 60 * time.Second}, sleep: sleepCtx}
}

func (p *Provider) Name() string { return "gemini:" + p.cfg.Model }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Temperature float64       `json:"temperature,omitempty"`
	// ReasoningEffort keeps the model's hidden thinking short (see providers/reasoning.go).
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

// Generate calls Gemini wrapped in one model-call span (provider + model +
// token usage + outcome).
func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	ctx, span := providers.StartGenerate(ctx, "gemini", p.cfg.Model)
	resp, err := p.generate(ctx, req)
	providers.EndGenerate(span, resp, err)
	return resp, err
}

func (p *Provider) generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	var messages []chatMessage
	if req.SystemPrompt != "" {
		messages = append(messages, chatMessage{Role: "system", Content: req.SystemPrompt})
	}
	messages = append(messages, chatMessage{Role: "user", Content: req.UserPrompt})

	body := chatRequest{
		Model:       p.cfg.Model,
		Messages:    messages,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,

		ReasoningEffort: providers.GeminiReasoningEffort(),
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("gemini: marshal request: %w", err)
	}

	var respBody []byte
	for attempt := 1; ; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
		if err != nil {
			return providers.GenerateResponse{}, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

		var retryAfter string
		var failure error
		httpResp, err := p.client.Do(httpReq)
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return providers.GenerateResponse{}, ctx.Err()
			}
			// A dropped or reset connection is as transient as a 503.
			failure = fmt.Errorf("gemini: request failed: %w", err)
		default:
			body, _ := io.ReadAll(httpResp.Body)
			httpResp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
			if httpResp.StatusCode == http.StatusOK {
				respBody = body
			} else {
				failure = fmt.Errorf("gemini: status %d: %s", httpResp.StatusCode, string(body))
				if !retryableStatus(httpResp.StatusCode) {
					return providers.GenerateResponse{}, failure // a bad key or request will not get better
				}
				retryAfter = httpResp.Header.Get("Retry-After")
			}
		}
		if failure == nil {
			break
		}
		if attempt >= maxAttempts {
			return providers.GenerateResponse{}, fmt.Errorf("%w (after %d attempts)", failure, attempt)
		}
		if err := p.sleep(ctx, retryDelay(attempt, retryAfter)); err != nil {
			return providers.GenerateResponse{}, err
		}
	}

	var cr chatResponse
	if err := json.Unmarshal(respBody, &cr); err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("gemini: parse response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return providers.GenerateResponse{}, fmt.Errorf("gemini: no choices returned")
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

func (p *Provider) Health(ctx context.Context) error {
	if p.cfg.APIKey == "" {
		return fmt.Errorf("gemini: no API key configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := p.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: "Reply with OK.",
		UserPrompt:   "ping",
		MaxTokens:    5,
	})
	return err
}
