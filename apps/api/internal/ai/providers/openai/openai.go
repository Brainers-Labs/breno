// Package openai implements the ModelProvider interface against OpenAI's
// Chat Completions API, giving the platform a third independent text-
// generation backend alongside Qwen and Anthropic (PE audit item 8: "Model
// selection"). Enabled when OPENAI_API_KEY is set.
package openai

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
	defaultBaseURL = "https://api.openai.com/v1"
	defaultModel   = "gpt-4o"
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

func (p *Provider) Name() string { return "openai:" + p.cfg.Model }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Temperature float64       `json:"temperature,omitempty"`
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

// Generate calls OpenAI's Chat Completions API wrapped in one model-call span
// (provider + model + token usage + outcome).
func (p *Provider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	ctx, span := providers.StartGenerate(ctx, "openai", p.cfg.Model)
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
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("openai: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return providers.GenerateResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("openai: request failed: %w", err)
	}
	defer httpResp.Body.Close()
	respBody, _ := io.ReadAll(httpResp.Body)

	if httpResp.StatusCode != http.StatusOK {
		return providers.GenerateResponse{}, fmt.Errorf("openai: status %d: %s", httpResp.StatusCode, string(respBody))
	}

	var cr chatResponse
	if err := json.Unmarshal(respBody, &cr); err != nil {
		return providers.GenerateResponse{}, fmt.Errorf("openai: parse response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return providers.GenerateResponse{}, fmt.Errorf("openai: no choices returned")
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
		return fmt.Errorf("openai: no API key configured")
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
