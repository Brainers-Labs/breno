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
	BaseURL  string
	Username string
	Password string
	HTTP     *http.Client
}

// NewClient returns a client for an OpenCode API root (for example
// http://127.0.0.1:4097/api).
func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Username: "opencode",
		HTTP:     &http.Client{Timeout: 30 * time.Minute},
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
	if c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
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
func (c *Client) CreateSession(ctx context.Context, title, agent, provider, model string) (string, error) {
	body := map[string]any{"title": title}
	if agent != "" {
		body["agent"] = agent
	}
	if provider != "" && model != "" {
		body["model"] = map[string]any{"providerID": provider, "id": model}
	}
	resp, err := c.do(ctx, http.MethodPost, "/session", body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("opencode: create session returned %d", resp.StatusCode)
	}
	var out struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("opencode: decode session: %w", err)
	}
	if out.ID == "" {
		out.ID = out.Data.ID
	}
	if out.ID == "" {
		return "", errors.New("opencode: session id missing")
	}
	return out.ID, nil
}

// Prompt submits a user message to the session. The agent runs after the
// prompt is accepted; call Wait before reading Messages.
func (c *Client) Prompt(ctx context.Context, sessionID, text string) error {
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/prompt", map[string]any{"text": text})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("opencode: prompt returned %d", resp.StatusCode)
	}
	return nil
}

// Wait blocks until the session agent loop becomes idle.
func (c *Client) Wait(ctx context.Context, sessionID string) error {
	resp, err := c.do(ctx, http.MethodPost, "/experimental/session/"+sessionID+"/wait", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("opencode: wait returned %d", resp.StatusCode)
	}
	return nil
}

// SessionInfo is the runtime's own view of a session.
type SessionInfo struct {
	ID      string `json:"id"`
	Outcome string `json:"outcome"`
}

// Session reads the runtime session, including its outcome.
func (c *Client) Session(ctx context.Context, sessionID string) (*SessionInfo, error) {
	resp, err := c.do(ctx, http.MethodGet, "/session/"+sessionID, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opencode: session returned %d", resp.StatusCode)
	}
	var out struct {
		Data SessionInfo `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("opencode: decode session: %w", err)
	}
	return &out.Data, nil
}

// Message is the subset of a v2 session message the adapter maps.
type Message struct {
	Type    string           `json:"type"`
	Content []MessageContent `json:"content"`
}

type MessageContent struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	State json.RawMessage `json:"state"`
}

type ToolState struct {
	Status string `json:"status"`
	Output string `json:"output"`
	Title  string `json:"title"`
	Error  string `json:"error"`
}

// Messages lists the session's messages, oldest first.
func (c *Client) Messages(ctx context.Context, sessionID string) ([]Message, error) {
	resp, err := c.do(ctx, http.MethodGet, "/session/"+sessionID+"/message", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opencode: messages returned %d", resp.StatusCode)
	}
	var out struct {
		Data []Message `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("opencode: decode messages: %w", err)
	}
	return out.Data, nil
}

// Abort stops a running session.
func (c *Client) Abort(ctx context.Context, sessionID string) error {
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/interrupt", nil)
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
	resp, err := c.do(ctx, http.MethodPost, "/session/"+sessionID+"/permission/"+permissionID+"/reply",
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
	if c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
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
