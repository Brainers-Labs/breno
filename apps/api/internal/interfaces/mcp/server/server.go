package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
)

type Server struct {
	registry *registry.ToolRegistry
	log      *slog.Logger
}

func NewServer(r *registry.ToolRegistry, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		registry: r,
		log:      log,
	}
}

func (s *Server) HandleMessage(ctx context.Context, msg *protocol.JSONRPCMessage) *protocol.JSONRPCMessage {
	session, hasSession := SessionFromContext(ctx)
	if hasSession {
		s.log.Info("MCP Server: handling message", slog.String("method", msg.Method), slog.String("session_id", session.ID.String()))
	}

	// Deny by default: every method that reads or acts on tenant data
	// requires an authenticated session bound to a real organization.
	// initialize is the only unauthenticated method (it establishes the
	// session). This closes the audit SEC-3 tenant-isolation bypass where
	// MCP tools executed with no org identity.
	if msg.Method != "initialize" {
		if !hasSession || session.OrganizationID == uuid.Nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidRequest, "Authenticated tenant session required", nil)
		}
	}

	// External scoped sessions get real knowledge tools only. The prompt and
	// resource surfaces are internal demos, so they are empty/denied outward
	// rather than serving simulated data to an external AI.
	if hasSession && session.scoped() {
		switch msg.Method {
		case "prompts/list":
			resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"prompts": []interface{}{}})
			return resp
		case "resources/list":
			resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"resources": []interface{}{}})
			return resp
		case "prompts/get", "resources/read":
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidRequest, "Not available to external tokens", nil)
		}
	}

	switch msg.Method {
	case "initialize":
		var params protocol.InitializeParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid initialize parameters", nil)
		}

		result := protocol.InitializeResult{
			ProtocolVersion: "2024-11-05",
			Capabilities: protocol.ServerCapabilities{
				// Advertise each capability as a populated object so clients
				// (Claude Desktop) reliably detect support; an empty map would
				// be dropped by omitempty.
				Tools:     map[string]interface{}{"listChanged": false},
				Prompts:   map[string]interface{}{"listChanged": false},
				Resources: map[string]interface{}{"listChanged": false, "subscribe": false},
			},
			ServerInfo: protocol.Implementation{
				Name:    "BrainersOS MCP Server",
				Version: "2.0.0",
			},
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "tools/list":
		tools := s.registry.ListTools()
		// A scoped (external token) session only ever sees the tools its scopes
		// unlock — advertising a tool it cannot call would just make clients fail.
		if session != nil && session.scoped() {
			allowed := tools[:0]
			for _, t := range tools {
				if session.AllowsTool(t.Name) {
					allowed = append(allowed, t)
				}
			}
			tools = allowed
		}
		result := map[string]interface{}{
			"tools": tools,
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid tools/call parameters", nil)
		}

		// Scope gate: enforced on call, not just hidden from the list.
		if session != nil && !session.AllowsTool(params.Name) {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidRequest, "Tool not permitted by this token's scopes", nil)
		}

		res, err := s.registry.ExecuteTool(ctx, params.Name, params.Arguments)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InternalError, err.Error(), nil)
		}

		// MCP tool result returns content array
		result := map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": fmt.Sprintf("%v", res),
				},
			},
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "prompts/list":
		prompts := s.registry.ListPrompts()
		result := map[string]interface{}{
			"prompts": prompts,
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "prompts/get":
		var params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid prompts/get parameters", nil)
		}

		res, err := s.registry.ExecutePrompt(ctx, params.Name, params.Arguments)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InternalError, err.Error(), nil)
		}

		result := map[string]interface{}{
			"description": "Prompt Template generated payload",
			"messages": []map[string]interface{}{
				{
					"role": "user",
					"content": map[string]interface{}{
						"type": "text",
						"text": res,
					},
				},
			},
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "resources/list":
		resources := s.registry.ListResources()
		result := map[string]interface{}{
			"resources": resources,
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid resources/read parameters", nil)
		}

		res, err := s.registry.ExecuteResource(ctx, params.URI)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InternalError, err.Error(), nil)
		}

		result := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"uri":      params.URI,
					"mimeType": "text/plain",
					"text":     res,
				},
			},
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	default:
		return protocol.NewErrorResponse(msg.ID, protocol.MethodNotFound, "Method not found", nil)
	}
}
