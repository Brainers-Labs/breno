package opencode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is the OpenCode HTTP API the adapter drives. It is the same surface
// the OpenCode SDK uses: sessions, async prompts, abort, permissions and the
// SSE event stream.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewClient returns a client for an OpenCode server root (for example
// http://127.0.0.1:4097).
func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 30 * time.Minute},
	}
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	return c.http().Do(req)
}

// Health checks the server.
func (c *Client) Health(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/global/health", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("opencode: health returned %d", resp.StatusCode)
	}
	return nil
}

// CreateSession creates an OpenCode session and returns its id.
func (c *Client) CreateSession(ctx context.Context, title string) (string, error) {
	resp, err := c.do(ctx, http.MethodPost, "/session", map[string]any{"title": title})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("opencode: create session returned %d", resp.StatusCode)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("opencode: decode session: %w", err)
	}
	if out.ID == "" {
		return "", errors.New("opencode: session id missing")
	}
	return out.ID, nil
}

// PromptAsync submits a prompt and returns when the server has accepted it.
func (c *Client) PromptAsync(ctx context.Context, sessionID, provider, model, agent, text string) error {
	body := map[string]any{
		"agent": agent,
		"parts": []map[string]any{{"type": "text", "text": text}},
	}
	if provider != "" && model != "" {
		body["model"] = map[string]any{"providerID": provider, "modelID": model}
	}
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/prompt_async", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("opencode: prompt returned %d", resp.StatusCode)
	}
	return nil
}

// PromptResponse is the part of OpenCode's message response the adapter maps.
type PromptResponse struct {
	Parts []PromptPart `json:"parts"`
}

type PromptPart struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Tool  string `json:"tool"`
	State struct {
		Status string `json:"status"`
		Output string `json:"output"`
		Title  string `json:"title"`
		Error  string `json:"error"`
	} `json:"state"`
}

// Prompt sends a prompt and waits for the completed assistant message.
func (c *Client) Prompt(ctx context.Context, sessionID, provider, model, agent, text string) (*PromptResponse, error) {
	body := map[string]any{
		"agent": agent,
		"parts": []map[string]any{{"type": "text", "text": text}},
	}
	if provider != "" && model != "" {
		body["model"] = map[string]any{"providerID": provider, "modelID": model}
	}
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/message", body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opencode: prompt returned %d", resp.StatusCode)
	}
	var out PromptResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("opencode: decode prompt: %w", err)
	}
	return &out, nil
}

// Abort stops a running session.
func (c *Client) Abort(ctx context.Context, sessionID string) error {
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/abort", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("opencode: abort returned %d", resp.StatusCode)
	}
	return nil
}

// ReplyPermission answers an OpenCode permission request.
func (c *Client) ReplyPermission(ctx context.Context, sessionID, permissionID, response string) error {
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/permissions/"+permissionID,
		map[string]any{"response": response})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("opencode: permission reply returned %d", resp.StatusCode)
	}
	return nil
}

// Events follows the OpenCode SSE stream until the context is cancelled or
// the sink returns an error.
func (c *Client) Events(ctx context.Context, sink func([]byte) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/event", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("opencode: event stream returned %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		if err := sink([]byte(strings.TrimPrefix(line, "data: "))); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return sc.Err()
}
