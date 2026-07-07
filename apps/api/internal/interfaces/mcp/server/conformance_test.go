package server

import (
	"context"
	"encoding/json"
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
	reg.RegisterTool("echo", "echo tool", nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) { return "ok", nil })
	srv := NewServer(reg, nil)
	sess := NewSession(uuid.New(), uuid.New())
	return srv, ContextWithSession(context.Background(), sess)
}

func TestConformance_InitializeEnvelope(t *testing.T) {
	srv, ctx := newTestServer()
	params, _ := json.Marshal(protocol.InitializeParams{ProtocolVersion: "2024-11-05"})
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
	params, _ := json.Marshal(map[string]interface{}{"name": "echo", "arguments": map[string]interface{}{}})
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
