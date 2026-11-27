package anthropic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"company-brain/api/internal/ai/providers"
)

// GenerateStream implements providers.StreamingProvider against the Messages
// API's SSE mode ("stream": true): content_block_delta events carry text
// increments; message_delta carries final usage/stop_reason.
func (p *Provider) GenerateStream(ctx context.Context, req providers.GenerateRequest) (<-chan providers.StreamChunk, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	body := struct {
		messagesRequest
		Stream bool `json:"stream"`
	}{
		messagesRequest: messagesRequest{
			Model:       p.cfg.Model,
			MaxTokens:   maxTokens,
			System:      req.SystemPrompt,
			Temperature: req.Temperature,
			Messages:    []messageContent{{Role: "user", Content: req.UserPrompt}},
		},
		Stream: true,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("anthropic: marshal stream request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", apiVersion)
	httpReq.Header.Set("Accept", "text/event-stream")

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: stream request failed: %w", err)
	}
	if httpResp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(httpResp.Body)
		httpResp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
		return nil, fmt.Errorf("anthropic: stream status %d: %s", httpResp.StatusCode, string(respBody))
	}

	ch := make(chan providers.StreamChunk, 16)
	go func() {
		defer close(ch)
		defer httpResp.Body.Close()

		var full strings.Builder
		resp := providers.GenerateResponse{ModelUsed: p.cfg.Model}

		scanner := bufio.NewScanner(httpResp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var evt struct {
				Type  string `json:"type"`
				Delta struct {
					Type       string `json:"type"`
					Text       string `json:"text"`
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
				Message struct {
					Model string `json:"model"`
					Usage struct {
						InputTokens int `json:"input_tokens"`
					} `json:"usage"`
				} `json:"message"`
				Usage struct {
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &evt); err != nil {
				continue // ignore unparseable keep-alives
			}

			switch evt.Type {
			case "message_start":
				if evt.Message.Model != "" {
					resp.ModelUsed = evt.Message.Model
				}
				resp.PromptTokens = evt.Message.Usage.InputTokens
			case "content_block_delta":
				if evt.Delta.Type == "text_delta" && evt.Delta.Text != "" {
					full.WriteString(evt.Delta.Text)
					select {
					case ch <- providers.StreamChunk{Text: evt.Delta.Text}:
					case <-ctx.Done():
						ch <- providers.StreamChunk{Done: true, Err: ctx.Err()}
						return
					}
				}
			case "message_delta":
				resp.FinishReason = evt.Delta.StopReason
				resp.OutputTokens = evt.Usage.OutputTokens
			case "error":
				ch <- providers.StreamChunk{Done: true, Err: fmt.Errorf("anthropic: stream error: %s", evt.Error.Message)}
				return
			}
		}
		if err := scanner.Err(); err != nil {
			ch <- providers.StreamChunk{Done: true, Err: fmt.Errorf("anthropic: stream read: %w", err)}
			return
		}

		resp.Content = full.String()
		resp.TotalTokens = resp.PromptTokens + resp.OutputTokens
		ch <- providers.StreamChunk{Done: true, Response: resp}
	}()

	return ch, nil
}
