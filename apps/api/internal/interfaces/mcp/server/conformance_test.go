package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
)

// MCP protocol conformance suite (H4.5). These assert the wire contract a real
// client (e.g. Claude Desktop) depends on: JSON-RPC 2.0 envelope, the
// initialize handshake shape, and standard error codes. They complement the
// tenant-isolation tests and stand in for a live-client integration, which is
// documented in docs/portal/MCP_CLIENT.md.

func newTestServer() (*Server, context.Context) {
	reg := registry.NewToolRegistry()
	reg.RegisterTool("search", "search tool", nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) { return "ok", nil })
	srv := NewServer(reg, nil)
	sess := NewSession(uuid.New(), uuid.New())
	return srv, ContextWithSession(context.Background(), sess)
}

func TestConformance_InitializeEnvelope(t *testing.T) {
	srv, ctx := newTestServer()
	params, _ := json.Marshal(protocol.InitializeParams{ProtocolVersion: "2025-06-18"})
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "initialize", Params: params, ID: 1})

	if resp.JSONRPC != "2.0" {
		t.Errorf("response must carry jsonrpc=2.0, got %q", resp.JSONRPC)
	}
	if resp.Error != nil {
		t.Fatalf("initialize returned error: %v", resp.Error)
	}
	if resp.ID != 1 {
		t.Errorf("response id must echo the request id, got %v", resp.ID)
	}
	var result protocol.InitializeResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("initialize result not decodable: %v", err)
	}
	if result.ProtocolVersion == "" || result.ServerInfo.Name == "" {
		t.Errorf("initialize must return protocolVersion and serverInfo, got %+v", result)
	}
	if result.Capabilities.Tools == nil {
		t.Error("initialize must advertise a tools capability")
	}
	if result.Capabilities.Prompts == nil {
		t.Error("initialize must advertise a prompts capability")
	}
}

func TestConformance_UnknownMethodReturnsMethodNotFound(t *testing.T) {
	srv, ctx := newTestServer()
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "does/notExist", ID: 7})
	if resp.Error == nil {
		t.Fatal("unknown method must return an error")
	}
	if resp.Error.Code != protocol.MethodNotFound {
		t.Errorf("expected MethodNotFound (%d), got %d", protocol.MethodNotFound, resp.Error.Code)
	}
	if resp.ID != 7 {
		t.Errorf("error response must echo the request id, got %v", resp.ID)
	}
}

func TestConformance_ToolsListShape(t *testing.T) {
	srv, ctx := newTestServer()
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "tools/list", ID: 2})
	if resp.Error != nil {
		t.Fatalf("tools/list errored: %v", resp.Error)
	}
	var result struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("tools/list result not decodable: %v", err)
	}
	if len(result.Tools) == 0 || result.Tools[0].Name == "" {
		t.Errorf("tools/list must return named tools, got %+v", result.Tools)
	}
}

func TestConformance_ToolsCallContentBlock(t *testing.T) {
	srv, ctx := newTestServer()
	params, _ := json.Marshal(map[string]interface{}{"name": "search", "arguments": map[string]interface{}{}})
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "tools/call", Params: params, ID: 3})
	if resp.Error != nil {
		t.Fatalf("tools/call errored: %v", resp.Error)
	}
	// MCP tool results are a content array of typed blocks.
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("tools/call result not decodable: %v", err)
	}
	if len(result.Content) == 0 || result.Content[0].Type != "text" {
		t.Errorf("tools/call must return a text content block, got %+v", result.Content)
	}
}

func TestConformance_MalformedParamsReturnsInvalidParams(t *testing.T) {
	srv, ctx := newTestServer()
	// tools/call with non-object params.
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "tools/call", Params: json.RawMessage(`"not-an-object"`), ID: 4})
	if resp.Error == nil || resp.Error.Code != protocol.InvalidParams {
		t.Errorf("malformed tools/call params must return InvalidParams (%d), got %+v", protocol.InvalidParams, resp.Error)
	}
}

func TestConformance_VersionNegotiation(t *testing.T) {
	srv, ctx := newTestServer()
	for req, want := range map[string]string{
		"2025-06-18": "2025-06-18", "2025-03-26": "2025-03-26", "2024-11-05": "2024-11-05",
		"1999-01-01": protocol.LatestProtocolVersion, "": protocol.LatestProtocolVersion,
	} {
		params, _ := json.Marshal(protocol.InitializeParams{ProtocolVersion: req})
		resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "initialize", Params: params, ID: 1})
		var res protocol.InitializeResult
		_ = json.Unmarshal(resp.Result, &res)
		if res.ProtocolVersion != want {
			t.Errorf("requested %q: negotiated %q, want %q", req, res.ProtocolVersion, want)
		}
	}
}

func TestConformance_ToolFailuresAreIsErrorResults(t *testing.T) {
	reg := registry.NewToolRegistry()
	reg.RegisterTool("fetch", "", nil, func(context.Context, map[string]interface{}) (interface{}, error) {
		return nil, errors.New("document not found")
	})
	reg.RegisterTool("capture_note", "", nil, func(context.Context, map[string]interface{}) (interface{}, error) { return "saved", nil })
	srv := NewServer(reg, nil)
	ctx := ContextWithSession(context.Background(), NewScopedSession(uuid.New(), uuid.New(), []string{"read"}))

	callTool := func(name string) *protocol.JSONRPCMessage {
		params, _ := json.Marshal(map[string]interface{}{"name": name, "arguments": map[string]interface{}{}})
		return srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "tools/call", Params: params, ID: 9})
	}
	isError := func(resp *protocol.JSONRPCMessage) (bool, string) {
		var r struct {
			Content []struct{ Text string } `json:"content"`
			IsError bool                    `json:"isError"`
		}
		_ = json.Unmarshal(resp.Result, &r)
		if len(r.Content) == 0 {
			return r.IsError, ""
		}
		return r.IsError, r.Content[0].Text
	}

	// A failing tool: a result with isError, not a JSON-RPC error.
	resp := callTool("fetch")
	if resp.Error != nil {
		t.Fatalf("tool failure must not be a protocol error: %+v", resp.Error)
	}
	if ok, text := isError(resp); !ok || text != "document not found" {
		t.Errorf("want isError result with the message, got %v %q", ok, text)
	}
	// Missing scope: isError naming the scope.
	if ok, text := isError(callTool("capture_note")); !ok || !strings.Contains(text, `"write"`) {
		t.Errorf("missing scope: want isError naming write, got %v %q", ok, text)
	}
	// Unknown tool: JSON-RPC invalid params.
	if resp := callTool("query_knowledge"); resp.Error == nil || resp.Error.Code != protocol.InvalidParams {
		t.Errorf("unknown tool: want -32602, got %+v", resp.Error)
	}
}

func TestConformance_NotificationsAndPing(t *testing.T) {
	srv, ctx := newTestServer()
	if resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "notifications/initialized"}); resp != nil {
		t.Errorf("a notification must get no response, got %+v", resp)
	}
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "ping", ID: "p1"})
	if resp == nil || resp.Error != nil || string(resp.Result) != "{}" {
		t.Errorf("ping: %+v", resp)
	}
}

func TestResponseMarshal_NullIDOnParseError(t *testing.T) {
	b, _ := json.Marshal(protocol.NewErrorResponse(nil, protocol.ParseError, "bad", nil))
	if !strings.Contains(string(b), `"id":null`) {
		t.Errorf("error response must carry id:null, got %s", b)
	}
	b, _ = json.Marshal(&protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "notifications/x"})
	if strings.Contains(string(b), `"id"`) {
		t.Errorf("notification must not carry an id, got %s", b)
	}
}
