// Package anthropic implements the ModelProvider interface against the
// Anthropic Messages API, giving the platform a second, independent LLM
// backend (audit AI-6). Enabled when ANTHROPIC_API_KEY is set.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"company-brain/api/internal/ai/providers"
)

const (
	defaultBaseURL = "https://api.anthropic.com/v1"
	apiVersion     = "2023-06-01"
	// Default to a current Claude model; overridable via config.
	defaultModel = "claude-sonnet-5"
)

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
}

type Provider struct {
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
	return &Provider{cfg: cfg, client: &http.Client{Timeout: 60 * time.Second}}
}

func (p *Provider) Name() string { return "anthropic:" + p.cfg.Model }

type messagesRequest struct {
	Model       string           `json:"model"`
	MaxTokens   int              `json:"max_tokens"`
	System      string           `json:"system,omitempty"`
	Temperature float64          `json:"temperature,omitempty"`
	Messages    []messageContent `json:"messages"`
}

type messageContent struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type messagesResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// Generate calls the Anthropic Messages API wrapped in one model-call span
// (provider + model + token usage + outcome).
func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	ctx, span := providers.StartGenerate(ctx, "anthropic", p.cfg.Model)
	resp, err := p.generate(ctx, req)
	providers.EndGenerate(span, resp, err)
	return resp, err
}

func (p *Provider) generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	body := messagesRequest{
		Model:       p.cfg.Model,
		MaxTokens:   maxTokens,
		System:      req.SystemPrompt,
		Temperature: req.Temperature,
		Messages:    []messageContent{{Role: "user", Content: req.UserPrompt}},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/messages", bytes.NewReader(payload))
	if err != nil {
		return providers.GenerateResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", apiVersion)

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("anthropic: request failed: %w", err)
	}
	defer httpResp.Body.Close()
	respBody, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode != http.StatusOK {
		return providers.GenerateResponse{}, fmt.Errorf("anthropic: status %d: %s", httpResp.StatusCode, string(respBody))
	}

	var mr messagesResponse
	if err := json.Unmarshal(respBody, &mr); err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("anthropic: parse response: %w", err)
	}
	text := ""
	for _, c := range mr.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}
	return providers.GenerateResponse{
		Content:      text,
		PromptTokens: mr.Usage.InputTokens,
		OutputTokens: mr.Usage.OutputTokens,
		TotalTokens:  mr.Usage.InputTokens + mr.Usage.OutputTokens,
		ModelUsed:    mr.Model,
		FinishReason: mr.StopReason,
	}, nil
}

func (p *Provider) Health(ctx context.Context) error {
	if p.cfg.APIKey == "" {
		return fmt.Errorf("anthropic: no API key configured")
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
