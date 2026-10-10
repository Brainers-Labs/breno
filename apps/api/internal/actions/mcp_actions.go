package actions

import (
	"context"
	"encoding/json"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// mcpConnectorKey is the connector key of every MCP tool action; the action
// name is "<server slug>/<tool>" (ADR-017).
const mcpConnectorKey = "mcp"

// MCPTools is the MCP gateway as actions use it: the per-workspace registry
// of enabled tools and the call behind an approved one.
type MCPTools interface {
	ToolRisk(ctx context.Context, orgID uuid.UUID, action string) (actionpolicy.Risk, bool, error)
	CallTool(ctx context.Context, orgID uuid.UUID, action string, args json.RawMessage) (json.RawMessage, error)
}

// SetMCP wires the MCP gateway.
func (s *Service) SetMCP(m MCPTools) { s.mcp = m }

// toolRisk resolves a tool's registered risk: the static registry for
// Breno's own connector actions, the workspace's reviewed tools for MCP.
func (s *Service) toolRisk(ctx context.Context, wsID uuid.UUID, connectorKey, action string) (actionpolicy.Risk, bool, error) {
	if connectorKey != mcpConnectorKey {
		r, ok := actionpolicy.ToolRisk(connectorKey, action)
		return r, ok && SupportsAction(connectorKey, action), nil
	}
	if s.mcp == nil {
		return "", false, nil
	}
	return s.mcp.ToolRisk(ctx, wsID, action)
}

// mcpExecutor runs one MCP tool through the gateway, which re-checks that
// the tool is still enabled at execution time.
type mcpExecutor struct{ mcp MCPTools }

func (e *mcpExecutor) SupportsAction(string) bool { return true }

func (e *mcpExecutor) ExecuteAction(ctx context.Context, workspaceID, _ uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	return e.mcp.CallTool(ctx, workspaceID, action, payload)
}
