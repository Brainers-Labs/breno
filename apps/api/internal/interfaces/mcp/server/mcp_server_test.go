package server

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
)

func TestMCPRegistryAndToolCalls(t *testing.T) {
	reg := registry.NewToolRegistry()
	reg.RegisterTool(
		"test_tool",
		"A test tool for validation",
		nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			return "Hello Test", nil
		},
	)

	tools := reg.ListTools()
	if len(tools) != 1 || tools[0].Name != "test_tool" {
		t.Errorf("expected test_tool to be registered, got %v", tools)
	}

	res, err := reg.ExecuteTool(context.Background(), "test_tool", nil)
	if err != nil {
		t.Fatalf("failed to execute tool: %v", err)
	}
	if res != "Hello Test" {
		t.Errorf("expected 'Hello Test', got '%v'", res)
	}
}

func TestInitializeHandshake(t *testing.T) {
	reg := registry.NewToolRegistry()
	srv := NewServer(reg, nil)

	orgID := uuid.New()
	sess := NewSession(orgID, uuid.New())
	sessionCtx := ContextWithSession(context.Background(), sess)

	params := protocol.InitializeParams{
		ProtocolVersion: "2024-11-05",
		ClientInfo: protocol.Implementation{
			Name:    "Claude Desktop",
			Version: "1.0.0",
		},
	}
	paramsBytes, _ := json.Marshal(params)

	msg := &protocol.JSONRPCMessage{
		JSONRPC: "2.0",
		Method:  "initialize",
		Params:  paramsBytes,
		ID:      1,
	}

	resp := srv.HandleMessage(sessionCtx, msg)
	if resp.Error != nil {
		t.Fatalf("unexpected initialization error: %s", resp.Error.Message)
	}

	var result protocol.InitializeResult
	_ = json.Unmarshal(resp.Result, &result)

	if result.ProtocolVersion != "2024-11-05" {
		t.Errorf("expected version 2024-11-05, got %s", result.ProtocolVersion)
	}
}

func TestTenantIsolation(t *testing.T) {
	reg := registry.NewToolRegistry()
	srv := NewServer(reg, nil)

	// Session with EMPTY organization ID
	sess := NewSession(uuid.Nil, uuid.New())
	sess.OrganizationID = uuid.Nil
	sessionCtx := ContextWithSession(context.Background(), sess)

	msg := &protocol.JSONRPCMessage{
		JSONRPC: "2.0",
		Method:  "tools/list",
		ID:      1,
	}

	resp := srv.HandleMessage(sessionCtx, msg)
	if resp.Error == nil {
		t.Errorf("expected tenant isolation block to trigger error, got success response")
	}
}

// TestTenantIsolation_NoSessionDenied is the SEC-3 acceptance test: an MCP
// request carrying no session context at all must be denied, not silently
// executed. Before H0.7 the server logged a warning and proceeded.
func TestTenantIsolation_NoSessionDenied(t *testing.T) {
	reg := registry.NewToolRegistry()
	reg.RegisterTool("list_documents", "", nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			return "LEAKED", nil
		})
	srv := NewServer(reg, nil)

	for _, method := range []string{"tools/list", "tools/call", "resources/read", "prompts/get"} {
		msg := &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: method, ID: 1}
		resp := srv.HandleMessage(context.Background(), msg) // no session
		if resp.Error == nil {
			t.Errorf("method %q executed without a tenant session; expected denial", method)
		}
	}
}

// TestTenantIsolation_ValidOrgAllowed proves the gate is not simply
// deny-all: a real org session reaches tool execution.
func TestTenantIsolation_ValidOrgAllowed(t *testing.T) {
	reg := registry.NewToolRegistry()
	executed := false
	reg.RegisterTool("list_sources", "", nil,
		func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
			org, err := OrgFromContext(ctx)
			if err != nil {
				return nil, err
			}
			executed = true
			return org.String(), nil
		})
	srv := NewServer(reg, nil)

	sess := NewSession(uuid.New(), uuid.New())
	ctx := ContextWithSession(context.Background(), sess)

	params, _ := json.Marshal(map[string]interface{}{"name": "list_sources"})
	msg := &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "tools/call", Params: params, ID: 1}
	resp := srv.HandleMessage(ctx, msg)
	if resp.Error != nil {
		t.Fatalf("valid-org tool call was denied: %s", resp.Error.Message)
	}
	if !executed {
		t.Error("tool handler did not execute for a valid tenant session")
	}
}
