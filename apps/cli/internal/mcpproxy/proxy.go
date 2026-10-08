// Package mcpproxy bridges a local stdio MCP client (Claude Desktop, Cursor,
// Claude Code configured with a command) to Breno's Streamable HTTP MCP
// endpoint. Each newline-delimited JSON-RPC message read from stdin is POSTed
// to the endpoint; every JSON-RPC message in the reply (JSON or SSE) is
// written to stdout as one line. The proxy keeps the Mcp-Session-Id and
// MCP-Protocol-Version headers, re-opens an expired session transparently,
// and ends the session (DELETE) on EOF.
//
// It serves exactly the tools the token's scopes grant, over the same real
// tools and read rule as any remote client — nothing is simulated locally.
package mcpproxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Proxy is one stdio ↔ HTTP bridge.
type Proxy struct {
	Endpoint string // e.g. https://api.example.com/mcp
	Token    string // sirmx_mcp_* bearer token
	HTTP     *http.Client
	Log      io.Writer // diagnostics (stderr); never stdout

	mu        sync.Mutex
	out       io.Writer
	sessionID string
	version   string
	initMsg   []byte // the client's initialize, replayed if the session expires
}

type rpcEnvelope struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

func (p *Proxy) logf(format string, args ...any) {
	if p.Log != nil {
		fmt.Fprintf(p.Log, "[breno mcp] "+format+"\n", args...)
	}
}

func (p *Proxy) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	// Answers can take a minute; SSE keep-alives hold the connection.
	return &http.Client{Timeout: 3 * time.Minute}
}

// Run pumps stdin to the endpoint until EOF or ctx is done.
func (p *Proxy) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	p.out = out
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		msg := append([]byte(nil), line...)
		if err := p.forward(ctx, msg, true); err != nil {
			p.logf("%v", err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	p.close()
	return sc.Err()
}

func (p *Proxy) post(ctx context.Context, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+p.Token)
	p.mu.Lock()
	if p.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", p.sessionID)
		if p.version != "" {
			req.Header.Set("MCP-Protocol-Version", p.version)
		}
	}
	p.mu.Unlock()
	return p.client().Do(req)
}

// forward sends one message and relays the reply.
func (p *Proxy) forward(ctx context.Context, msg []byte, retry bool) error {
	var env rpcEnvelope
	_ = json.Unmarshal(msg, &env)
	isInit := env.Method == "initialize"
	if isInit {
		p.mu.Lock()
		p.sessionID, p.version, p.initMsg = "", "", msg
		p.mu.Unlock()
	}

	resp, err := p.post(ctx, msg)
	if err != nil {
		p.replyError(env.ID, -32000, "Breno is unreachable: "+err.Error())
		return err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusAccepted:
		return nil
	case resp.StatusCode == http.StatusNotFound && !isInit && retry && p.reopen(ctx):
		// The session expired or was ended server-side: re-initialized
		// transparently, so resend.
		return p.forward(ctx, msg, false)
	case resp.StatusCode == http.StatusUnauthorized:
		p.replyError(env.ID, -32001, "Breno rejected the MCP token (invalid, expired or revoked). Create a new one in Breno → Connect AI.")
		return fmt.Errorf("unauthorized (401)")
	}

	if isInit {
		p.mu.Lock()
		p.sessionID = resp.Header.Get("Mcp-Session-Id")
		p.mu.Unlock()
	}
	payloads, err := readPayloads(resp)
	if err != nil {
		p.replyError(env.ID, -32000, "could not read Breno's response: "+err.Error())
		return err
	}
	for _, pl := range payloads {
		if isInit {
			var r rpcEnvelope
			if json.Unmarshal(pl, &r) == nil && len(r.Result) > 0 {
				var res struct {
					ProtocolVersion string `json:"protocolVersion"`
				}
				_ = json.Unmarshal(r.Result, &res)
				p.mu.Lock()
				p.version = res.ProtocolVersion
				p.mu.Unlock()
			}
		}
		p.write(pl)
	}
	if len(payloads) == 0 && resp.StatusCode >= 400 && len(env.ID) > 0 {
		p.replyError(env.ID, -32000, fmt.Sprintf("Breno returned HTTP %d", resp.StatusCode))
	}
	return nil
}

// reopen replays the client's initialize (and initialized notification)
// to get a fresh session, swallowing the replies the client already saw.
func (p *Proxy) reopen(ctx context.Context) bool {
	p.mu.Lock()
	initMsg := p.initMsg
	p.sessionID = ""
	p.mu.Unlock()
	if initMsg == nil {
		return false
	}
	resp, err := p.post(ctx, initMsg)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	sid := resp.Header.Get("Mcp-Session-Id")
	if resp.StatusCode != http.StatusOK || sid == "" {
		return false
	}
	p.mu.Lock()
	p.sessionID = sid
	p.mu.Unlock()
	note, _ := json.Marshal(map[string]string{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if r, err := p.post(ctx, note); err == nil {
		r.Body.Close()
	}
	p.logf("session expired; reconnected")
	return true
}

// readPayloads returns each JSON-RPC message in a JSON or SSE response; a
// JSON batch array is split into its messages (stdio carries one per line).
func readPayloads(resp *http.Response) ([][]byte, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var raw [][]byte
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		var data []string
		flush := func() {
			if len(data) > 0 {
				raw = append(raw, []byte(strings.Join(data, "\n")))
				data = nil
			}
		}
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimRight(line, "\r")
			switch {
			case line == "":
				flush()
			case strings.HasPrefix(line, "data:"):
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		flush()
	} else if len(bytes.TrimSpace(body)) > 0 {
		raw = append(raw, body)
	}
	var out [][]byte
	for _, r := range raw {
		r = bytes.TrimSpace(r)
		if len(r) > 0 && r[0] == '[' {
			var batch []json.RawMessage
			if json.Unmarshal(r, &batch) == nil {
				for _, m := range batch {
					out = append(out, m)
				}
				continue
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// write emits one message as a single compact line.
func (p *Proxy) write(msg []byte) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, msg); err != nil {
		return
	}
	buf.WriteByte('\n')
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.out.Write(buf.Bytes())
}

func (p *Proxy) replyError(id json.RawMessage, code int, message string) {
	if len(id) == 0 || string(id) == "null" {
		return // a notification: nothing to answer
	}
	b, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0", "id": id, "error": map[string]interface{}{"code": code, "message": message},
	})
	p.write(b)
}

// close ends the session server-side (best effort).
func (p *Proxy) close() {
	p.mu.Lock()
	sid := p.sessionID
	p.mu.Unlock()
	if sid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, p.Endpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Mcp-Session-Id", sid)
	if resp, err := p.client().Do(req); err == nil {
		resp.Body.Close()
	}
}
