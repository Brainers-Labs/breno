package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
)

// prompts_test.go covers the prompts/list and prompts/get wire contract:
// shape, unknown prompts, required arguments, and session gating.

func newPromptTestServer(t *testing.T) (*Server, context.Context) {
	t.Helper()
	reg := registry.NewToolRegistry()
	reg.RegisterPrompt("echo", "Repeats its input", []registry.PromptArgument{
		{Name: "text", Description: "Text to repeat", Required: true},
	}, func(ctx context.Context, args map[string]string) (string, error) {
		return "said: " + args["text"], nil
	})
	srv := NewServer(reg, nil)
	return srv, ContextWithSession(context.Background(), NewSession(uuid.New(), uuid.New()))
}

func TestPrompts_ListShape(t *testing.T) {
	srv, ctx := newPromptTestServer(t)
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/list", ID: 3})
	if resp.Error != nil {
		t.Fatalf("prompts/list errored: %v", resp.Error)
	}
	var result struct {
		Prompts []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Arguments   []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Required    bool   `json:"required"`
			} `json:"arguments"`
		} `json:"prompts"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("prompts/list result not decodable: %v", err)
	}
	if len(result.Prompts) != 1 {
		t.Fatalf("expected 1 prompt, got %d", len(result.Prompts))
	}
	p := result.Prompts[0]
	if p.Name != "echo" || p.Description == "" {
		t.Errorf("unexpected prompt entry: %+v", p)
	}
	if len(p.Arguments) != 1 || p.Arguments[0].Name != "text" || !p.Arguments[0].Required {
		t.Errorf("arguments must carry name/description/required, got %+v", p.Arguments)
	}
}

func TestPrompts_GetReturnsMessage(t *testing.T) {
	srv, ctx := newPromptTestServer(t)
	params, _ := json.Marshal(map[string]interface{}{
		"name": "echo",
		"arguments": map[string]string{
			"text": "hello",
		},
	})
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/get", Params: params, ID: 4})
	if resp.Error != nil {
		t.Fatalf("prompts/get errored: %v", resp.Error)
	}
	var result struct {
		Description string `json:"description"`
		Messages    []struct {
			Role    string `json:"role"`
			Content struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("prompts/get result not decodable: %v", err)
	}
	if result.Description != "Repeats its input" {
		t.Errorf("prompt description missing, got %q", result.Description)
	}
	if len(result.Messages) != 1 || result.Messages[0].Role != "user" {
		t.Fatalf("expected one user message, got %+v", result.Messages)
	}
	c := result.Messages[0].Content
	if c.Type != "text" || !strings.Contains(c.Text, "said: hello") {
		t.Errorf("message content must be the rendered text, got %+v", c)
	}
}

func TestPrompts_GetUnknownPromptIsProtocolError(t *testing.T) {
	srv, ctx := newPromptTestServer(t)
	params, _ := json.Marshal(map[string]string{"name": "no-such-prompt"})
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/get", Params: params, ID: 5})
	if resp.Error == nil || resp.Error.Code != protocol.InvalidParams {
		t.Fatalf("unknown prompt must be InvalidParams, got %+v", resp.Error)
	}
}

func TestPrompts_GetMissingRequiredArgument(t *testing.T) {
	srv, ctx := newPromptTestServer(t)
	params, _ := json.Marshal(map[string]string{"name": "echo"})
	resp := srv.HandleMessage(ctx, &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: "prompts/get", Params: params, ID: 6})
	if resp.Error == nil || resp.Error.Code != protocol.InvalidParams {
		t.Fatalf("missing required argument must be InvalidParams, got %+v", resp.Error)
	}
	if !strings.Contains(resp.Error.Message, "text") {
		t.Errorf("error should name the missing argument, got %q", resp.Error.Message)
	}
}

// Mutation check companion: an unauthenticated request must still be denied
// even for prompt methods (the global session gate is the rule that matters).
func TestPrompts_WithoutSessionDenied(t *testing.T) {
	srv, _ := newPromptTestServer(t)
	for _, method := range []string{"prompts/list", "prompts/get"} {
		resp := srv.HandleMessage(context.Background(), &protocol.JSONRPCMessage{JSONRPC: "2.0", Method: method, ID: 9})
		if resp.Error == nil {
			t.Errorf("method %q executed without a tenant session; expected denial", method)
		}
	}
}
