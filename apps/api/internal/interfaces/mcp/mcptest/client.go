// Package mcptest is a minimal scripted MCP client over Streamable HTTP for
// tests: initialize → notifications/initialized → tools/list → tools/call →
// DELETE, with the session and protocol-version headers handled the way a
// real client (Claude, ChatGPT, the MCP SDKs) handles them.
package mcptest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Client talks to one MCP endpoint with one bearer token.
type Client struct {
	URL       string
	Token     string
	Origin    string
	SessionID string
	Version   string
	// SSE asks for text/event-stream as well as JSON (as real clients do).
	SSE    bool
	HTTP   *http.Client
	nextID int
}

// Response is one HTTP exchange.
type Response struct {
	Status  int
	Header  http.Header
	Body    []byte
	Message *RPC   // the single JSON-RPC response, when there is one
	Batch   []*RPC // the responses to a batch
}

// RPC is a decoded JSON-RPC response.
type RPC struct {
	ID     interface{}     `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// Do sends a raw body with the given method and the client's headers.
func (c *Client) Do(method string, body []byte) (*Response, error) {
	req, err := http.NewRequest(method, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.SSE {
		req.Header.Set("Accept", "application/json, text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.Origin != "" {
		req.Header.Set("Origin", c.Origin)
	}
	if c.SessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.SessionID)
	}
	if c.Version != "" && c.SessionID != "" {
		req.Header.Set("MCP-Protocol-Version", c.Version)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := &Response{Status: resp.StatusCode, Header: resp.Header, Body: raw}
	payloads := [][]byte{raw}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		payloads = nil
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
		for sc.Scan() {
			if line := sc.Text(); strings.HasPrefix(line, "data: ") {
				payloads = append(payloads, []byte(strings.TrimPrefix(line, "data: ")))
			}
		}
	}
	for _, p := range payloads {
		p = bytes.TrimSpace(p)
		if len(p) == 0 {
			continue
		}
		if p[0] == '[' {
			_ = json.Unmarshal(p, &out.Batch)
			continue
		}
		var m RPC
		if json.Unmarshal(p, &m) == nil {
			if out.Message == nil {
				out.Message = &m
			} else {
				out.Batch = append(out.Batch, &m)
			}
		}
	}
	return out, nil
}

// Request sends one JSON-RPC request.
func (c *Client) Request(method string, params interface{}) (*Response, error) {
	c.nextID++
	msg := map[string]interface{}{"jsonrpc": "2.0", "id": c.nextID, "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	return c.Do(http.MethodPost, b)
}

// Notify sends one JSON-RPC notification.
func (c *Client) Notify(method string) (*Response, error) {
	b, _ := json.Marshal(map[string]interface{}{"jsonrpc": "2.0", "method": method})
	return c.Do(http.MethodPost, b)
}

// Initialize opens a session at version and sends notifications/initialized.
func (c *Client) Initialize(version string) (*Response, error) {
	c.SessionID = ""
	resp, err := c.Request("initialize", map[string]interface{}{
		"protocolVersion": version,
		"capabilities":    map[string]interface{}{},
		"clientInfo":      map[string]interface{}{"name": "mcptest", "version": "1"},
	})
	if err != nil {
		return nil, err
	}
	if resp.Status != http.StatusOK || resp.Message == nil || resp.Message.Error != nil {
		return resp, fmt.Errorf("initialize: status %d: %s", resp.Status, resp.Body)
	}
	var res struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(resp.Message.Result, &res)
	c.Version = res.ProtocolVersion
	c.SessionID = resp.Header.Get("Mcp-Session-Id")
	if c.SessionID == "" {
		return resp, fmt.Errorf("initialize: no Mcp-Session-Id")
	}
	n, err := c.Notify("notifications/initialized")
	if err != nil {
		return resp, err
	}
	if n.Status != http.StatusAccepted {
		return resp, fmt.Errorf("notifications/initialized: status %d", n.Status)
	}
	return resp, nil
}

// ToolNames lists the tools the session sees.
func (c *Client) ToolNames() ([]string, error) {
	resp, err := c.Request("tools/list", map[string]interface{}{})
	if err != nil {
		return nil, err
	}
	if resp.Message == nil || resp.Message.Error != nil {
		return nil, fmt.Errorf("tools/list: status %d: %s", resp.Status, resp.Body)
	}
	var res struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resp.Message.Result, &res); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(res.Tools))
	for _, t := range res.Tools {
		names = append(names, t.Name)
	}
	return names, nil
}

// ToolResult is a decoded tools/call result.
type ToolResult struct {
	Text    string
	IsError bool
}

// CallTool runs a tool and returns its text content and isError flag.
func (c *Client) CallTool(name string, args interface{}) (*ToolResult, error) {
	if args == nil {
		args = map[string]interface{}{}
	}
	resp, err := c.Request("tools/call", map[string]interface{}{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	if resp.Message == nil {
		return nil, fmt.Errorf("tools/call %s: status %d: %s", name, resp.Status, resp.Body)
	}
	if resp.Message.Error != nil {
		return nil, fmt.Errorf("tools/call %s: rpc error %d %s", name, resp.Message.Error.Code, resp.Message.Error.Message)
	}
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(resp.Message.Result, &res); err != nil {
		return nil, err
	}
	out := &ToolResult{IsError: res.IsError}
	if len(res.Content) > 0 {
		out.Text = res.Content[0].Text
	}
	return out, nil
}

// Close ends the session with DELETE.
func (c *Client) Close() (*Response, error) { return c.Do(http.MethodDelete, nil) }
