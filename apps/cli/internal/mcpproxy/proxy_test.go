package mcpproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBreno mimics the Streamable HTTP endpoint: initialize issues a
// session, later calls require it, tools/call answers over SSE, DELETE ends.
type fakeBreno struct {
	mu       sync.Mutex
	sessions map[string]bool
	n        int
	deleted  []string
	versions []string
}

func (f *fakeBreno) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer sirmx_mcp_ok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	sid := r.Header.Get("Mcp-Session-Id")
	if r.Method == http.MethodDelete {
		delete(f.sessions, sid)
		f.deleted = append(f.deleted, sid)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	_ = json.Unmarshal(body, &m)
	if m.Method == "initialize" {
		f.n++
		id := fmt.Sprintf("s%d", f.n)
		f.sessions[id] = true
		w.Header().Set("Mcp-Session-Id", id)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2025-06-18"}}`, m.ID)
		return
	}
	if !f.sessions[sid] {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.versions = append(f.versions, r.Header.Get("MCP-Protocol-Version"))
	if len(m.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if m.Method == "tools/call" {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, ": keep-alive\n\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"real\"}],\"isError\":false}}\n\n", m.ID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, "{\n  \"jsonrpc\": \"2.0\", \"id\": %s, \"result\": {\"tools\": []}\n}", m.ID)
}

func (f *fakeBreno) expireAll() {
	f.mu.Lock()
	f.sessions = map[string]bool{}
	f.mu.Unlock()
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestProxy_SessionSSEAndClose(t *testing.T) {
	fb := &fakeBreno{sessions: map[string]bool{}}
	srv := httptest.NewServer(fb)
	defer srv.Close()

	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"q"}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	p := &Proxy{Endpoint: srv.URL, Token: "sirmx_mcp_ok"}
	if err := p.Run(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	got := lines(out.String())
	if len(got) != 3 {
		t.Fatalf("want 3 response lines (no reply to the notification), got %d:\n%s", len(got), out.String())
	}
	for i, id := range []string{`"id":1`, `"id":2`, `"id":3`} {
		if !strings.Contains(got[i], id) || strings.Contains(got[i], "\n") {
			t.Errorf("line %d = %s", i, got[i])
		}
	}
	if !strings.Contains(got[2], `"text":"real"`) {
		t.Errorf("SSE tool result not relayed: %s", got[2])
	}
	for _, v := range fb.versions {
		if v != "2025-06-18" {
			t.Errorf("MCP-Protocol-Version header %q", v)
		}
	}
	if len(fb.deleted) != 1 || fb.deleted[0] != "s1" {
		t.Errorf("session not ended on EOF: %v", fb.deleted)
	}
}

func TestProxy_ReopensExpiredSession(t *testing.T) {
	fb := &fakeBreno{sessions: map[string]bool{}}
	srv := httptest.NewServer(fb)
	defer srv.Close()
	pr, pw := io.Pipe()
	var out safeBuf
	p := &Proxy{Endpoint: srv.URL, Token: "sirmx_mcp_ok"}
	done := make(chan error)
	go func() { done <- p.Run(context.Background(), pr, &out) }()
	fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	waitLines(t, &out, 2)
	fb.expireAll()
	fmt.Fprintln(pw, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	waitLines(t, &out, 3)
	pw.Close()
	<-done
	got := lines(out.String())
	if !strings.Contains(got[2], `"id":3`) || strings.Contains(got[2], "error") {
		t.Errorf("after expiry: %s", got[2])
	}
	if fb.n != 2 {
		t.Errorf("want a transparent re-initialize, got %d initializes", fb.n)
	}
}

func TestProxy_UnauthorizedBecomesRPCError(t *testing.T) {
	srv := httptest.NewServer(&fakeBreno{sessions: map[string]bool{}})
	defer srv.Close()
	var out bytes.Buffer
	p := &Proxy{Endpoint: srv.URL, Token: "sirmx_mcp_bad"}
	_ = p.Run(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"initialize","params":{}}`+"\n"), &out)
	if !strings.Contains(out.String(), `"id":7`) || !strings.Contains(out.String(), "Connect AI") {
		t.Errorf("401 not reported to the client: %s", out.String())
	}
}

type safeBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *safeBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func waitLines(t *testing.T, b *safeBuf, n int) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if len(lines(b.String())) >= n {
			return
		}
		<-timeAfter()
	}
	t.Fatalf("timed out waiting for %d lines: %s", n, b.String())
}

func timeAfter() <-chan time.Time { return time.After(10 * time.Millisecond) }
