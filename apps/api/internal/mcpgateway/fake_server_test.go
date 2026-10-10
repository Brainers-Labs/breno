package mcpgateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// fakeMCP is a minimal Streamable HTTP MCP server for tests.
type fakeMCP struct {
	mu        sync.Mutex
	token     string // required bearer token, if set
	sse       bool   // answer requests as event streams
	tools     []Tool
	pageSize  int
	calls     []map[string]any
	callError bool
	sessions  int
	deleted   int
	lastProto string
}

func (f *fakeMCP) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.token != "" && r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodDelete {
			f.deleted++
			return
		}
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params map[string]any  `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			w.WriteHeader(400)
			return
		}
		if msg.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != fmt.Sprintf("s-%d", f.sessions) {
			w.WriteHeader(400) // requests after initialize must carry the session
			return
		}
		f.lastProto = r.Header.Get("MCP-Protocol-Version")
		if msg.ID == nil { // notification
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch msg.Method {
		case "initialize":
			f.sessions++
			w.Header().Set("Mcp-Session-Id", fmt.Sprintf("s-%d", f.sessions))
			result = map[string]any{"protocolVersion": ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{"name": "fake", "version": "1.2.3"}}
		case "tools/list":
			start := 0
			if c, ok := msg.Params["cursor"].(string); ok {
				fmt.Sscan(c, &start)
			}
			end := len(f.tools)
			if f.pageSize > 0 && start+f.pageSize < end {
				end = start + f.pageSize
			}
			res := map[string]any{"tools": f.tools[start:end]}
			if end < len(f.tools) {
				res["nextCursor"] = fmt.Sprint(end)
			}
			result = res
		case "tools/call":
			f.calls = append(f.calls, msg.Params)
			if msg.Params["name"] == "missing" {
				writeRPC(w, f.sse, msg.ID, nil, map[string]any{"code": -32602, "message": "Unknown tool: missing"})
				return
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "created ENG-7"}}, "isError": f.callError}
		default:
			writeRPC(w, f.sse, msg.ID, nil, map[string]any{"code": -32601, "message": "method not found"})
			return
		}
		writeRPC(w, f.sse, msg.ID, result, nil)
	})
}

func writeRPC(w http.ResponseWriter, sse bool, id json.RawMessage, result, rpcErr any) {
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		msg["error"] = rpcErr
	} else {
		msg["result"] = result
	}
	b, _ := json.Marshal(msg)
	if sse {
		w.Header().Set("Content-Type", "text/event-stream")
		// A notification first: the client must skip it.
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{}}\n\n")
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func startFake(t *testing.T, f *fakeMCP) string {
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	return srv.URL + "/mcp"
}

func testTools() []Tool {
	return []Tool{
		{Name: "create_issue", Description: "Create an issue", InputSchema: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}`),
			Annotations: json.RawMessage(`{"destructiveHint":false}`)},
		{Name: "search_issues", Description: "Search issues", InputSchema: json.RawMessage(`{"type":"object"}`), Annotations: json.RawMessage(`{"readOnlyHint":true}`)},
		{Name: "delete_project", Description: "Delete a project", InputSchema: json.RawMessage(`{"type":"object"}`), Annotations: json.RawMessage(`{"destructiveHint":true}`)},
	}
}
