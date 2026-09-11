package tools

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"
	"github.com/google/uuid"
)

func TestDemoToolsCoverage(t *testing.T) {
	reg := registry.NewToolRegistry()
	RegisterSearchTools(reg)
	RegisterGraphTools(reg)
	RegisterReasoningTools(reg)
	RegisterPlanningTools(reg)
	RegisterWorkflowTools(reg)
	RegisterReportTools(reg)
	RegisterTrustTools(reg)
	RegisterMemoryTools(reg)
	RegisterEventsTools(reg)

	sess := server.NewSession(uuid.New(), uuid.New())
	ctx := server.ContextWithSession(context.Background(), sess)

	calls := []struct {
		tool string
		args json.RawMessage
	}{
		{"query_knowledge", json.RawMessage(`{"question":"q"}`)},
		{"search", json.RawMessage(`{"query":"q"}`)},
		{"graph_summary", json.RawMessage(`{}`)},
		{"graph_impact", json.RawMessage(`{"entity_id":"e1"}`)},
		{"reason", json.RawMessage(`{"prompt":"p"}`)},
		{"plan", json.RawMessage(`{"objective":"o"}`)},
		{"workflow_list", json.RawMessage(`{}`)},
		{"generate_report", json.RawMessage(`{"report_type":"daily"}`)},
		{"audit", json.RawMessage(`{"entity_id":"e1"}`)},
		{"history", json.RawMessage(`{"memory_id":"m1"}`)},
		{"publish", json.RawMessage(`{"event_type":"t","payload":{}}`)},
	}
	for _, c := range calls {
		if _, err := reg.ExecuteTool(ctx, c.tool, c.args); err != nil {
			t.Fatalf("tool %q failed: %v", c.tool, err)
		}
	}
}
