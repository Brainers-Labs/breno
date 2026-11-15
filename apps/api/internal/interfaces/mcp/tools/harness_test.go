package tools

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/harness"
	"company-brain/api/internal/interfaces/mcp/registry"
	"company-brain/api/internal/interfaces/mcp/server"

	"github.com/google/uuid"
)

type fakeHarness struct {
	got      harness.ApprovalRequest
	approval *approvals.Approval
	view     *harness.ApprovalView
	err      error
}

func (f *fakeHarness) RequestApproval(_ context.Context, _ uuid.UUID, req harness.ApprovalRequest) (*approvals.Approval, error) {
	f.got = req
	return f.approval, f.err
}

func (f *fakeHarness) ApprovalStatus(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*harness.ApprovalView, error) {
	return f.view, f.err
}

func TestRequestApprovalTool(t *testing.T) {
	org, user, sessionID := uuid.New(), uuid.New(), uuid.New()
	approvalID := uuid.New()
	fake := &fakeHarness{approval: &approvals.Approval{
		ID: approvalID, SubjectID: sessionID, Status: approvals.StatusPending,
		Risk: actionpolicy.RiskHigh, Title: "Open a PR", ExpiresAt: time.Now().Add(time.Hour),
	}}
	reg := registry.NewToolRegistry()
	RegisterHarnessTools(reg, HarnessDeps{Service: fake})
	ctx := server.ContextWithSession(context.Background(), server.NewScopedSession(org, user, []string{"read", "write"}))

	args := map[string]interface{}{
		"session_id":  sessionID.String(),
		"title":       "Open a PR",
		"reason":      "code change",
		"risk":        "high",
		"payload":     map[string]interface{}{"repo": "breno"},
		"ttl_minutes": float64(60),
	}
	raw, _ := json.Marshal(args)
	got, err := reg.ExecuteTool(ctx, "request_approval", raw)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	m, ok := got.(map[string]interface{})
	if !ok || m["approval_id"] != approvalID {
		t.Fatalf("unexpected result: %#v", got)
	}
	if fake.got.SessionID != sessionID || fake.got.UserID != user || fake.got.Risk != actionpolicy.RiskHigh {
		t.Fatalf("unexpected request: %+v", fake.got)
	}
	if fake.got.TTL != time.Hour {
		t.Fatalf("ttl = %s, want 1h", fake.got.TTL)
	}
	if string(fake.got.Payload) != `{"repo":"breno"}` {
		t.Fatalf("payload = %s", fake.got.Payload)
	}
}

func TestApprovalStatusTool(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	id := uuid.New()
	fake := &fakeHarness{view: &harness.ApprovalView{ID: id, Status: "approved", SessionState: "running"}}
	reg := registry.NewToolRegistry()
	RegisterHarnessTools(reg, HarnessDeps{Service: fake})
	ctx := server.ContextWithSession(context.Background(), server.NewScopedSession(org, user, []string{"read"}))
	raw, _ := json.Marshal(map[string]interface{}{"approval_id": id.String()})
	got, err := reg.ExecuteTool(ctx, "approval_status", raw)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.(*harness.ApprovalView).Status != "approved" {
		t.Fatalf("unexpected view: %#v", got)
	}
}

func TestHarnessToolsRequireSession(t *testing.T) {
	reg := registry.NewToolRegistry()
	RegisterHarnessTools(reg, HarnessDeps{Service: &fakeHarness{}})
	if _, err := reg.ExecuteTool(context.Background(), "approval_status", json.RawMessage(`{"approval_id":"00000000-0000-0000-0000-000000000001"}`)); err == nil {
		t.Fatal("expected an error without a session")
	}
}

func TestHarnessToolScopes(t *testing.T) {
	org, user := uuid.New(), uuid.New()
	read := server.NewScopedSession(org, user, []string{"read"})
	if !read.AllowsTool("approval_status") {
		t.Fatal("read should allow approval_status")
	}
	if read.AllowsTool("request_approval") {
		t.Fatal("read must not allow request_approval")
	}
	write := server.NewScopedSession(org, user, []string{"write"})
	if !write.AllowsTool("request_approval") {
		t.Fatal("write should allow request_approval")
	}
}
