package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/registry"
	"github.com/google/uuid"
)

// ServerName / ServerVersion identify Breno to MCP clients.
const (
	ServerName    = "breno"
	ServerTitle   = "Breno — Organizational Memory Layer"
	ServerVersion = "3.0.0"
)

// instructions tell the connected model what this server is for.
const instructions = `Breno is the organizational memory layer for this workspace: documents, notes, links, meetings and synced sources the user is allowed to read.
Use "search" to find relevant items (ranked passages with ids), then "fetch" to read an item in full. Use "ask_knowledge" for a cited answer composed by Breno, "list_documents" / "list_sources" to browse, and "capture_note" / "capture_url" (write scope) to save new knowledge.
Cite items by their url. Results only ever include what the token's owner may read.`

// ResourceProvider exposes knowledge items as MCP resources
// (breno://document/{id}).
type ResourceProvider interface {
	ListResources(ctx context.Context, cursor string) ([]registry.Resource, string, error)
	ReadResource(ctx context.Context, uri string) (text, mimeType string, err error)
}

// ResourceTemplate is the resource URI template advertised to clients.
const ResourceTemplate = "breno://document/{id}"

type Server struct {
	registry  *registry.ToolRegistry
	resources ResourceProvider
	log       *slog.Logger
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

// SetResources enables documents-as-resources (read scope).
func (s *Server) SetResources(p ResourceProvider) { s.resources = p }

// errorResult is a tool result reporting a failure to the model (isError),
// as opposed to a protocol error: the model can read it and recover.
func errorResult(id interface{}, msg string) *protocol.JSONRPCMessage {
	resp, _ := protocol.NewResponse(id, map[string]interface{}{
		"content": []map[string]interface{}{{"type": "text", "text": msg}},
		"isError": true,
	})
	return resp
}

// HandleMessage processes one JSON-RPC message. Notifications (and
// responses from the client) produce no response (nil).
func (s *Server) HandleMessage(ctx context.Context, msg *protocol.JSONRPCMessage) *protocol.JSONRPCMessage {
	session, hasSession := SessionFromContext(ctx)

	// A client response or a notification gets no reply.
	if msg.Method == "" {
		return nil
	}
	if msg.IsNotification() {
		return nil
	}
	if hasSession {
		s.log.Debug("mcp: handling message", slog.String("method", msg.Method), slog.String("session_id", session.ID.String()))
	}

	// Deny by default: every method that reads or acts on tenant data
	// requires an authenticated session bound to a real organization.
	// initialize and ping are the only methods allowed without one.
	if msg.Method != "initialize" && msg.Method != "ping" {
		if !hasSession || session.OrganizationID == uuid.Nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidRequest, "Authenticated tenant session required", nil)
		}
	}

	switch msg.Method {
	case "initialize":
		var params protocol.InitializeParams
		if len(msg.Params) > 0 {
			if err := json.Unmarshal(msg.Params, &params); err != nil {
				return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid initialize parameters", nil)
			}
		}
		caps := protocol.ServerCapabilities{
			Tools:   map[string]interface{}{"listChanged": false},
			Prompts: map[string]interface{}{"listChanged": false},
		}
		if s.resources != nil {
			caps.Resources = map[string]interface{}{"listChanged": false, "subscribe": false}
		}
		result := protocol.InitializeResult{
			ProtocolVersion: protocol.NegotiateVersion(params.ProtocolVersion),
			Capabilities:    caps,
			ServerInfo:      protocol.Implementation{Name: ServerName, Title: ServerTitle, Version: ServerVersion},
			Instructions:    instructions,
		}
		resp, _ := protocol.NewResponse(msg.ID, result)
		return resp

	case "ping":
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{})
		return resp

	case "tools/list":
		tools := s.registry.ListTools()
		// A session only ever sees the tools its scopes unlock — advertising
		// a tool it cannot call would just make clients fail.
		allowed := make([]registry.Tool, 0, len(tools))
		for _, t := range tools {
			if session.AllowsTool(t.Name) {
				allowed = append(allowed, t)
			}
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"tools": allowed})
		return resp

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid tools/call parameters", nil)
		}
		if !s.registry.HasTool(params.Name) || !session.ToolVisible(params.Name) {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Unknown tool: "+params.Name, nil)
		}
		// Scope gate: enforced on call, not just hidden from the list.
		if !session.AllowsTool(params.Name) {
			return errorResult(msg.ID, fmt.Sprintf("This token lacks the %q scope required by %s. Create a token with that scope in Breno → Connect AI.", scopeForTool[params.Name], params.Name))
		}

		res, err := s.registry.ExecuteTool(ctx, params.Name, params.Arguments)
		if err != nil {
			if errors.Is(err, registry.ErrInvalidArguments) {
				return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, err.Error(), nil)
			}
			// Tool failures go back to the model as a result it can read
			// (MCP isError), not as a protocol error.
			return errorResult(msg.ID, err.Error())
		}
		text, ok := res.(string)
		if !ok {
			b, err := json.Marshal(res)
			if err != nil {
				return errorResult(msg.ID, "tool returned an unencodable result")
			}
			text = string(b)
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{
			"content": []map[string]interface{}{{"type": "text", "text": text}},
			"isError": false,
		})
		return resp

	case "prompts/list":
		prompts := s.registry.ListPrompts()
		out := make([]map[string]interface{}, 0, len(prompts))
		for _, p := range prompts {
			entry := map[string]interface{}{"name": p.Name, "description": p.Description}
			if len(p.Arguments) > 0 {
				args := make([]map[string]interface{}, 0, len(p.Arguments))
				for _, a := range p.Arguments {
					args = append(args, map[string]interface{}{
						"name":        a.Name,
						"description": a.Description,
						"required":    a.Required,
					})
				}
				entry["arguments"] = args
			}
			out = append(out, entry)
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"prompts": out})
		return resp

	case "prompts/get":
		var params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil || params.Name == "" {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid prompts/get parameters", nil)
		}
		prompt, ok := s.registry.GetPrompt(params.Name)
		if !ok {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Unknown prompt: "+params.Name, nil)
		}
		for _, a := range prompt.Arguments {
			if a.Required && strings.TrimSpace(params.Arguments[a.Name]) == "" {
				return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, fmt.Sprintf("Missing required argument %q for prompt %s", a.Name, params.Name), nil)
			}
		}
		text, err := s.registry.ExecutePrompt(ctx, params.Name, params.Arguments)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidRequest, err.Error(), nil)
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{
			"description": prompt.Description,
			"messages": []map[string]interface{}{{
				"role":    "user",
				"content": map[string]interface{}{"type": "text", "text": text},
			}},
		})
		return resp

	case "resources/list", "resources/templates/list", "resources/read":
		return s.handleResources(ctx, session, msg)

	default:
		return protocol.NewErrorResponse(msg.ID, protocol.MethodNotFound, "Method not found", nil)
	}
}

func (s *Server) handleResources(ctx context.Context, session *Session, msg *protocol.JSONRPCMessage) *protocol.JSONRPCMessage {
	enabled := s.resources != nil && session.HasScope("read")
	switch msg.Method {
	case "resources/templates/list":
		templates := []map[string]interface{}{}
		if enabled {
			templates = append(templates, map[string]interface{}{
				"uriTemplate": ResourceTemplate,
				"name":        "document",
				"title":       "Breno knowledge item",
				"description": "The full text of one knowledge item by id",
				"mimeType":    "text/markdown",
			})
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"resourceTemplates": templates})
		return resp
	case "resources/list":
		if !enabled {
			resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{"resources": []interface{}{}})
			return resp
		}
		var params struct {
			Cursor string `json:"cursor"`
		}
		if len(msg.Params) > 0 {
			_ = json.Unmarshal(msg.Params, &params)
		}
		list, next, err := s.resources.ListResources(ctx, params.Cursor)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, err.Error(), nil)
		}
		out := map[string]interface{}{"resources": list}
		if next != "" {
			out["nextCursor"] = next
		}
		resp, _ := protocol.NewResponse(msg.ID, out)
		return resp
	default: // resources/read
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil || params.URI == "" {
			return protocol.NewErrorResponse(msg.ID, protocol.InvalidParams, "Invalid resources/read parameters", nil)
		}
		if !enabled {
			return protocol.NewErrorResponse(msg.ID, ResourceNotFound, "Resource not found", map[string]interface{}{"uri": params.URI})
		}
		text, mime, err := s.resources.ReadResource(ctx, params.URI)
		if err != nil {
			return protocol.NewErrorResponse(msg.ID, ResourceNotFound, "Resource not found", map[string]interface{}{"uri": params.URI})
		}
		resp, _ := protocol.NewResponse(msg.ID, map[string]interface{}{
			"contents": []map[string]interface{}{{"uri": params.URI, "mimeType": mime, "text": text}},
		})
		return resp
	}
}

// ResourceNotFound is the MCP error code for an unknown resource.
const ResourceNotFound = -32002
