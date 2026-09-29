package integration

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/actions"
	agentdomain "company-brain/api/internal/agent/domain"
	"company-brain/api/internal/agentdefs"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type slackStub struct{ calls int }

func (s *slackStub) SupportsAction(a string) bool { return a == "slack_post" }
func (s *slackStub) ExecuteAction(context.Context, uuid.UUID, uuid.UUID, string, json.RawMessage) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"ok":true,"ts":"1"}`), nil
}

// Phase 2 acceptance against real Postgres, as brainers_app with RLS
// enforced: a supervised agent's proposal waits in the approvals inbox, only
// an approver in the same workspace can release it, it then executes with a
// complete audit trail, and an expired approval can never run.
func TestGovernedAgentsAndApprovals(t *testing.T) {
	admin := testPool(t)
	app := appClient(t)
	a, b := newTeam(t, admin), newTeam(t, admin)
	t.Cleanup(func() {
		c := context.Background()
		for _, org := range []uuid.UUID{a.org, b.org} {
			_, _ = admin.Exec(c, `DELETE FROM actions WHERE workspace_id=$1`, org)
			_, _ = admin.Exec(c, `DELETE FROM approvals WHERE org_id=$1`, org)
			_, _ = admin.Exec(c, `DELETE FROM agent_definitions WHERE org_id=$1`, org)
			_, _ = admin.Exec(c, `DELETE FROM audit_logs WHERE org_id=$1`, org)
		}
	})

	ap := approvals.NewService(approvals.NewPGRepository(app.Pool), approvals.NewPGAudit(app.Pool), nil)
	actSvc := actions.NewService(actions.NewPGRepository(app.Pool), workspace.NewService(app), nil, actions.NewPGAuditWriter(app.Pool), ap, nil)
	ap.Handle(approvals.SubjectAction, actSvc)
	slack := &slackStub{}
	actSvc.RegisterExecutor("slack", slack)
	defs := agentdefs.NewService(agentdefs.NewPGRepository(app.Pool), agentdefs.NewPGAudit(app.Pool), nil)
	defs.SetProposer(actSvc)

	// Requests are scoped to their workspace, as the HTTP middleware does.
	asA := postgres.WithOrgID(context.Background(), a.org)
	asB := postgres.WithOrgID(context.Background(), b.org)

	if _, err := defs.Create(asA, a.org, a.member, "member", agentdefs.Spec{Name: "x", Runtime: agentdefs.RuntimeCustom, Instructions: "x"}); err == nil {
		t.Fatal("a member must not define agents")
	}
	d, err := defs.Create(asA, a.org, a.owner, "owner", agentdefs.Spec{
		Name: "Weekly reporter", Runtime: agentdefs.RuntimeCustom,
		Instructions: "Post the weekly summary.", ToolGrants: []string{"slack:slack_post"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := defs.Get(asB, b.org, d.ID); err == nil {
		t.Fatal("another workspace read the agent")
	}
	d2, err := defs.Update(asA, a.org, a.owner, "owner", d.ID, agentdefs.Spec{Instructions: "Post the weekly summary to #team.", ToolGrants: []string{"slack:slack_post"}})
	if err != nil || d2.CurrentVersion != 2 {
		t.Fatalf("update: %v", err)
	}

	// The member's run proposes a Slack post; the supervised policy holds it.
	v := 2
	task := &agentdomain.Task{ID: uuid.New(), OrgID: a.org, UserID: &a.member, AgentDefinitionID: &d.ID, AgentVersion: &v, Goal: "weekly summary"}
	out := defs.HandleProposals(asA, task, []agentdomain.ActionProposal{{
		ConnectorKey: "slack", Action: "slack_post", Payload: json.RawMessage(`{"channel":"#team","text":"Summary"}`), Reason: "Friday",
	}})
	if len(out) != 1 || out[0].Status != "waiting_for_approval" || out[0].ApprovalID == nil {
		t.Fatalf("outcome = %+v", out)
	}
	approvalID := *out[0].ApprovalID

	inboxA, err := ap.List(asA, a.org, a.owner, "owner", "")
	if err != nil || len(inboxA) != 1 || !inboxA[0].CanDecide || *inboxA[0].AgentVersion != 2 {
		t.Fatalf("owner inbox: %v %+v", err, inboxA)
	}
	if inboxB, _ := ap.List(asB, b.org, b.owner, "owner", ""); len(inboxB) != 0 {
		t.Fatal("workspace B sees workspace A's approvals")
	}
	if _, err := ap.Decide(asB, b.org, approvalID, b.owner, "owner", true, ""); err == nil {
		t.Fatal("an owner of another workspace approved it")
	}
	// A plain member (not the requester) can't decide.
	if _, err := ap.Decide(asA, a.org, approvalID, a.viewer, "member", true, ""); err == nil {
		t.Fatal("a non-approver decided")
	}

	res, err := ap.Decide(asA, a.org, approvalID, a.owner, "owner", true, "ship it")
	if err != nil || res.SubjectError != "" {
		t.Fatalf("approve: %v %+v", err, res)
	}
	act, err := actSvc.GetInWorkspace(asA, a.org, *out[0].ActionID)
	if err != nil || act.Status != actions.StatusExecuted || slack.calls != 1 {
		t.Fatalf("approved action should have executed: %v %+v calls=%d", err, act, slack.calls)
	}

	// Audit: the execution event carries agent, requester, approval and policy.
	var state []byte
	if err := admin.QueryRow(context.Background(), `SELECT after_state FROM audit_logs
		WHERE org_id=$1 AND action='action.executed' AND outcome='success' AND resource_id=$2`, a.org, act.ID.String()).Scan(&state); err != nil {
		t.Fatalf("execution audit: %v", err)
	}
	var audit map[string]any
	_ = json.Unmarshal(state, &audit)
	for _, k := range []string{"agent_id", "agent_version", "approval_id", "approved_by", "policy_decision", "requested_by", "risk"} {
		if audit[k] == nil {
			t.Fatalf("execution audit missing %s: %s", k, state)
		}
	}

	// A second proposal expires unanswered and can never run.
	out = defs.HandleProposals(asA, task, []agentdomain.ActionProposal{{ConnectorKey: "slack", Action: "slack_post", Payload: json.RawMessage(`{"text":"late"}`)}})
	late := *out[0].ApprovalID
	if _, err := admin.Exec(context.Background(), `UPDATE approvals SET expires_at = NOW() - interval '1 minute' WHERE id=$1`, late); err != nil {
		t.Fatal(err)
	}
	if _, err := ap.Decide(asA, a.org, late, a.owner, "owner", true, ""); err == nil {
		t.Fatal("an expired approval was approved")
	}
	lateAct, _ := actSvc.GetInWorkspace(asA, a.org, *out[0].ActionID)
	if lateAct.Status != actions.StatusExpired || slack.calls != 1 {
		t.Fatalf("expired action: %s, calls %d", lateAct.Status, slack.calls)
	}

	// Background sweeper under RLS, per workspace.
	out = defs.HandleProposals(asA, task, []agentdomain.ActionProposal{{ConnectorKey: "slack", Action: "slack_post", Payload: json.RawMessage(`{"text":"sweep"}`)}})
	_, _ = admin.Exec(context.Background(), `UPDATE approvals SET expires_at = NOW() - interval '1 minute' WHERE id=$1`, *out[0].ApprovalID)
	if n, err := ap.ExpireDue(postgres.WithOrgID(context.Background(), a.org), a.org); err != nil || n != 1 {
		t.Fatalf("sweeper expired %d, err %v", n, err)
	}

	// The database refuses a second open approval for the same subject.
	subject := uuid.New()
	req := approvals.Request{
		OrgID: a.org, SubjectType: approvals.SubjectAction, SubjectID: subject, Title: "one open approval",
		RequestedBy: &a.member, Decision: actionpolicy.Decide(actionpolicy.Input{
			Risk: actionpolicy.RiskMedium, Requester: actionpolicy.Requester{Kind: actionpolicy.KindUser, Role: "member"},
		}),
	}
	if _, err := ap.Request(asA, req); err != nil {
		t.Fatal(err)
	}
	if _, err := ap.Request(asA, req); err == nil {
		t.Fatal("two open approvals for one subject")
	}
}
