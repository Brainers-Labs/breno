package actions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// fakeMCPTools is a workspace's reviewed MCP tools: action → risk.
type fakeMCPTools struct {
	ws    uuid.UUID
	risks map[string]actionpolicy.Risk
	calls []string
}

func (f *fakeMCPTools) ToolRisk(_ context.Context, org uuid.UUID, action string) (actionpolicy.Risk, bool, error) {
	r, ok := f.risks[action]
	return r, ok && org == f.ws, nil
}

func (f *fakeMCPTools) CallTool(_ context.Context, org uuid.UUID, action string, args json.RawMessage) (json.RawMessage, error) {
	if _, ok := f.risks[action]; !ok || org != f.ws {
		return nil, errors.New("disabled")
	}
	f.calls = append(f.calls, action+" "+string(args))
	return json.RawMessage(`{"ok":true,"text":"done"}`), nil
}

func TestMCPToolRunsThroughGovernance(t *testing.T) {
	ws, other, actor := mustUUID(), mustUUID(), mustUUID()
	members := map[string]bool{actor.String() + ":" + ws.String(): true, actor.String() + ":" + other.String(): true}
	svc, repo, audit := setupService(members, nil, false, nil, nil)
	m := &fakeMCPTools{ws: ws, risks: map[string]actionpolicy.Risk{"tracker/create_issue": actionpolicy.RiskMedium}}
	svc.SetMCP(m)
	ctx := context.Background()

	// A person's MCP call is confirmed, then runs through the gateway.
	a, err := svc.RequestAction(ctx, workspace.Workspace{ID: ws}, actor, nil, "mcp", "tracker/create_issue", json.RawMessage(`{"title":"Ship"}`))
	if err != nil || a.Risk != "medium" {
		t.Fatalf("request %+v %v", a, err)
	}
	if _, err := svc.ConfirmAction(ctx, a.ID, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ExecuteAction(ctx, a.ID, actor, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.Get(ctx, a.ID); got.Status != StatusExecuted || len(m.calls) != 1 || m.calls[0] != `tracker/create_issue {"title":"Ship"}` {
		t.Fatalf("status %s calls %v", got.Status, m.calls)
	}
	if audit.last("action.executed", "success") == nil {
		t.Fatal("execution must be audited")
	}

	// Unreviewed tools, and other workspaces' tools, aren't registered.
	for _, c := range []struct {
		ws     uuid.UUID
		action string
	}{{ws, "tracker/delete_project"}, {other, "tracker/create_issue"}} {
		if _, err := svc.RequestAction(ctx, workspace.Workspace{ID: c.ws}, actor, nil, "mcp", c.action, nil); !errors.Is(err, ErrToolNotAllowedForWorkspace) {
			t.Fatalf("%s in %s: %v", c.action, c.ws, err)
		}
	}

	// A tool disabled after approval doesn't run.
	b, _ := svc.RequestAction(ctx, workspace.Workspace{ID: ws}, actor, nil, "mcp", "tracker/create_issue", json.RawMessage(`{}`))
	if _, err := svc.ConfirmAction(ctx, b.ID, actor); err != nil {
		t.Fatal(err)
	}
	delete(m.risks, "tracker/create_issue")
	if _, _, err := svc.ExecuteAction(ctx, b.ID, actor, nil); !errors.Is(err, ErrToolNotAllowedForWorkspace) {
		t.Fatalf("disabled after approval: %v", err)
	}
	if len(m.calls) != 1 {
		t.Fatal("a disabled tool must not be called")
	}
}

func TestAgentNeedsMCPGrant(t *testing.T) {
	ws, actor := mustUUID(), mustUUID()
	svc, _, _ := setupService(map[string]bool{actor.String() + ":" + ws.String(): true}, nil, false, nil, nil)
	m := &fakeMCPTools{ws: ws, risks: map[string]actionpolicy.Risk{"tracker/create_issue": actionpolicy.RiskMedium}}
	svc.SetMCP(m)
	trusted, _ := actionpolicy.Preset(actionpolicy.PresetTrusted)
	propose := func(p actionpolicy.AgentPolicy) (*Action, error) {
		return svc.ProposeAgentAction(context.Background(), AgentProposal{
			WorkspaceID: ws, LaunchedBy: actor, AgentDefinitionID: uuid.New(), AgentVersion: 1, Policy: p,
			ConnectorKey: "mcp", ActionName: "tracker/create_issue", Payload: json.RawMessage(`{"title":"x"}`),
		})
	}
	if _, err := propose(trusted); !errors.Is(err, ErrPolicyDenied) || len(m.calls) != 0 {
		t.Fatalf("ungranted MCP tool: %v", err)
	}
	trusted.ToolGrants = []string{"mcp:tracker/create_issue"}
	if err := trusted.Validate(); err != nil {
		t.Fatalf("MCP grant must validate: %v", err)
	}
	a, err := propose(trusted)
	if err != nil || a.Status != StatusExecuted || len(m.calls) != 1 {
		t.Fatalf("granted, trusted, medium risk runs: %+v %v", a, err)
	}
}
