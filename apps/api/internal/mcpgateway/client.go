// Package mcpgateway is Breno's MCP gateway (ADR-017, docs 09 §4): it
// connects a workspace to remote MCP servers, discovers their tools, and
// calls them — but only tools an owner or admin has reviewed and enabled,
// and only through the governed action path (policy → approvals → audit).
package mcpgateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// ProtocolVersion is the MCP revision the client speaks (Streamable HTTP).
const ProtocolVersion = "2025-06-18"

const maxResponse = 4 << 20

// Errors.
var (
	ErrBlockedAddress = errors.New("that address isn't reachable from Breno (private or local network)")
	ErrInsecureURL    = errors.New("MCP servers must use https")
)

// RPCError is a JSON-RPC error returned by the server.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("mcp error %d: %s", e.Code, e.Message) }

// Tool is one tool a server offers (tools/list).
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Annotations json.RawMessage `json:"annotations,omitempty"`
}

// CallResult is a tools/call result.
type CallResult struct {
	Content           []json.RawMessage `json:"content"`
	StructuredContent json.RawMessage   `json:"structuredContent,omitempty"`
	IsError           bool              `json:"isError"`
}

// Text joins the result's text content.
func (r *CallResult) Text() string {
	var parts []string
	for _, c := range r.Content {
		var t struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(c, &t) == nil && t.Type == "text" {
			parts = append(parts, t.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// ServerInfo is what the server says about itself on initialize.
type ServerInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

// Options configure a Client. AllowPrivate (plain http, private and local
// addresses) is for local development and tests only.
type Options struct {
	AllowPrivate bool
	Timeout      time.Duration
}

// Client calls remote MCP servers. It is safe for concurrent use; each
// operation runs in its own short session.
type Client struct {
	http         *http.Client
	allowPrivate bool
	ids          atomic.Int64
}

func NewClient(o Options) *Client {
	if o.Timeout == 0 {
		o.Timeout = 60 * time.Second
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	if !o.AllowPrivate {
		// Checked on the resolved address at connect time, so DNS tricks
		// and redirects can't reach internal services.
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || blockedIP(ip) {
				return ErrBlockedAddress
			}
			return nil
		}
	}
	tr := &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: o.Timeout}
	return &Client{http: &http.Client{Transport: tr, Timeout: o.Timeout}, allowPrivate: o.AllowPrivate}
}

func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() ||
		// Carrier-grade NAT and IPv4-mapped metadata ranges.
		(ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64)
}

// CheckURL validates a server URL before it is stored.
func (c *Client) CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("not a valid server URL")
	}
	if u.User != nil {
		return nil, fmt.Errorf("put credentials in a connection, not the URL")
	}
	if u.Scheme != "https" && !c.allowPrivate {
		return nil, ErrInsecureURL
	}
	return u, nil
}

// session is one initialized MCP session.
type session struct {
	c        *Client
	endpoint string
	token    string
	id       string
}

// Discover initializes a session and lists every tool.
func (c *Client) Discover(ctx context.Context, endpoint, token string) (*ServerInfo, []Tool, error) {
	s, info, err := c.open(ctx, endpoint, token)
	if err != nil {
		return nil, nil, err
	}
	defer s.close(ctx)
	var tools []Tool
	cursor := ""
	for page := 0; page < 50; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var res struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := s.request(ctx, "tools/list", params, &res); err != nil {
			return nil, nil, err
		}
		tools = append(tools, res.Tools...)
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	return info, tools, nil
}

// Call runs one tool.
func (c *Client) Call(ctx context.Context, endpoint, token, tool string, args json.RawMessage) (*CallResult, error) {
	s, _, err := c.open(ctx, endpoint, token)
	if err != nil {
		return nil, err
	}
	defer s.close(ctx)
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	var res CallResult
	if err := s.request(ctx, "tools/call", map[string]any{"name": tool, "arguments": args}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *Client) open(ctx context.Context, endpoint, token string) (*session, *ServerInfo, error) {
	if _, err := c.CheckURL(endpoint); err != nil {
		return nil, nil, err
	}
	s := &session{c: c, endpoint: endpoint, token: token}
	var init struct {
		ProtocolVersion string     `json:"protocolVersion"`
		ServerInfo      ServerInfo `json:"serverInfo"`
	}
	err := s.request(ctx, "initialize", map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "breno", "title": "Breno", "version": "1.0"},
	}, &init)
	if err != nil {
		return nil, nil, err
	}
	if err := s.notify(ctx, "notifications/initialized"); err != nil {
		return nil, nil, err
	}
	return s, &init.ServerInfo, nil
}

func (s *session) close(ctx context.Context) {
	if s.id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.endpoint, nil) // #nosec G704 -- endpoint is validated; the dialer blocks private/loopback IPs at connect time
	if err != nil {
		return
	}
	s.headers(req)
	if resp, err := s.c.http.Do(req); err == nil { // #nosec G704 -- endpoint is validated; the dialer blocks private/loopback IPs at connect time
		resp.Body.Close() // #nosec G104 -- best-effort cleanup; the primary error is returned
	}
}

func (s *session) headers(req *http.Request) {
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", ProtocolVersion)
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	if s.id != "" {
		req.Header.Set("Mcp-Session-Id", s.id)
	}
}

func (s *session) post(ctx context.Context, msg any) (*http.Response, error) {
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body)) // #nosec G704 -- endpoint is validated; the dialer blocks private/loopback IPs at connect time
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	s.headers(req)
	resp, err := s.c.http.Do(req) // #nosec G704 -- endpoint is validated; the dialer blocks private/loopback IPs at connect time
	if err != nil {
		if errors.Is(err, ErrBlockedAddress) {
			return nil, ErrBlockedAddress
		}
		return nil, fmt.Errorf("couldn't reach the MCP server: %w", err)
	}
	return resp, nil
}

func (s *session) notify(ctx context.Context, method string) error {
	resp, err := s.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponse))
	if resp.StatusCode >= 300 {
		return statusErr(resp.StatusCode)
	}
	return nil
}

func statusErr(code int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("the MCP server refused the credentials (%d) — check the connection", code)
	case http.StatusNotFound:
		return fmt.Errorf("no MCP server at that URL (404)")
	}
	return fmt.Errorf("the MCP server answered %d", code)
}

func (s *session) request(ctx context.Context, method string, params, out any) error {
	id := s.c.ids.Add(1)
	resp, err := s.post(ctx, map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" && s.id == "" {
		s.id = sid
	}
	if resp.StatusCode >= 300 {
		return statusErr(resp.StatusCode)
	}
	var raw []byte
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		raw, err = readSSE(resp.Body, id)
	} else {
		raw, err = io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
		if err == nil && len(raw) > maxResponse {
			err = fmt.Errorf("the MCP server's response is too large")
		}
	}
	if err != nil {
		return err
	}
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *RPCError       `json:"error"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return fmt.Errorf("the MCP server sent an unreadable response")
	}
	if msg.Error != nil {
		return msg.Error
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(msg.Result, out); err != nil {
		return fmt.Errorf("the MCP server sent an unexpected %s result", method)
	}
	return nil
}

// readSSE returns the JSON-RPC response with the given id from an event
// stream (servers may interleave notifications before it).
func readSSE(r io.Reader, id int64) ([]byte, error) {
	sc := bufio.NewScanner(io.LimitReader(r, maxResponse))
	sc.Buffer(make([]byte, 64<<10), maxResponse)
	var data strings.Builder
	flush := func() ([]byte, bool) {
		defer data.Reset()
		if data.Len() == 0 {
			return nil, false
		}
		var probe struct {
			ID json.RawMessage `json:"id"`
		}
		b := []byte(data.String())
		if json.Unmarshal(b, &probe) == nil && string(probe.ID) == fmt.Sprint(id) {
			return b, true
		}
		return nil, false
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if b, ok := flush(); ok {
				return b, nil
			}
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if b, ok := flush(); ok {
		return b, nil
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading the MCP server's stream: %w", err)
	}
	return nil, fmt.Errorf("the MCP server closed the stream without answering")
}
