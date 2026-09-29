package skills

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Against Postgres (TEST_PG_DSN: a throwaway database with every migration).

func setupPG(t *testing.T) (*Service, *pgxpool.Pool, Actor, Actor, Actor, uuid.UUID) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	org, other := uuid.New(), uuid.New()
	admin, member := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organizations (id, name) VALUES ($1, 'Skills A'), ($2, 'Skills B')`, []any{org, other}},
		{`INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'Admin', 'x', 'active'), ($3, $4, 'Member', 'x', 'active')`,
			[]any{admin, admin.String() + "@example.com", member, member.String() + "@example.com"}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(NewRepository(pool), NewPGAudit(pool))
	return svc, pool,
		Actor{OrgID: org, UserID: admin, Role: "admin"},
		Actor{OrgID: org, UserID: member, Role: "member"},
		Actor{OrgID: org, UserID: uuid.New(), Role: "viewer"},
		other
}

func refundContent(purpose string) Content {
	return Content{
		Purpose: purpose,
		Trigger: "A customer asks for a refund",
		Steps: []Step{
			{Text: "Find the order and confirm it was paid"},
			{Text: "If under $200, file the refund ticket", Tool: "jira:jira_issue_create"},
		},
		DecisionRules:  []string{"Refunds over $200 need finance approval"},
		ApprovalPoints: []string{"Before telling the customer the refund is done"},
		ExpectedOutput: "A refund ticket and a reply draft",
	}
}

func TestSkillLifecycle(t *testing.T) {
	svc, pool, admin, member, viewer, otherOrg := setupPG(t)
	ctx := context.Background()

	if _, err := svc.Draft(ctx, viewer, nil, DraftInput{Name: "Refunds", Content: refundContent("x")}); !errors.Is(err, ErrViewer) {
		t.Fatalf("viewer draft: %v", err)
	}
	bad := refundContent("Handle refunds")
	bad.Steps = []Step{{Text: "Do it", Tool: "made:up"}}
	if _, err := svc.Draft(ctx, member, nil, DraftInput{Name: "Refunds", Content: bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown tool: %v", err)
	}

	// A member drafts: a candidate nobody can use yet.
	sk, err := svc.Draft(ctx, member, nil, DraftInput{Name: "Refunds", Content: refundContent("Handle refund requests consistently")})
	if err != nil {
		t.Fatal(err)
	}
	if sk.Approved != nil || len(sk.Candidates) != 1 || sk.Candidates[0].Version != 1 || sk.Candidates[0].RequiredTools[0] != "jira:jira_issue_create" {
		t.Fatalf("draft %+v", sk)
	}
	if _, err := svc.Draft(ctx, member, nil, DraftInput{Name: "refunds", Content: refundContent("dup")}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := svc.Approved(ctx, admin.OrgID, []uuid.UUID{sk.ID}, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unapproved skill can't be attached: %v", err)
	}
	if got, _ := svc.Approved(ctx, admin.OrgID, []uuid.UUID{sk.ID}, false); len(got) != 0 {
		t.Fatal("a draft must never reach an agent")
	}

	// Only owners and admins approve.
	if _, err := svc.Review(ctx, member, sk.ID, 1, true, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member approve: %v", err)
	}
	sk, err = svc.Review(ctx, admin, sk.ID, 1, true, "matches how finance works")
	if err != nil || sk.Approved == nil || sk.Approved.Version != 1 || sk.Approved.LastValidated == nil || *sk.ApprovedVersion != 1 {
		t.Fatalf("approved %+v %v", sk, err)
	}
	if _, err := svc.Review(ctx, admin, sk.ID, 1, true, ""); !errors.Is(err, ErrNotCandidate) {
		t.Fatalf("re-approve: %v", err)
	}

	// A new draft doesn't change what agents use.
	if _, err := svc.Draft(ctx, member, &sk.ID, DraftInput{Content: refundContent("v2 with a mistake")}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Approved(ctx, admin.OrgID, []uuid.UUID{sk.ID}, false); len(got) != 1 || got[0].Version != 1 {
		t.Fatalf("agents keep v1 while v2 is a draft: %+v", got)
	}
	if _, err := svc.Review(ctx, admin, sk.ID, 2, false, "wrong threshold"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Draft(ctx, member, &sk.ID, DraftInput{Content: refundContent("Handle refunds; finance signs off above $200")}); err != nil {
		t.Fatal(err)
	}
	sk, err = svc.Review(ctx, admin, sk.ID, 3, true, "")
	if err != nil || sk.Approved.Version != 3 {
		t.Fatalf("v3 %+v %v", sk, err)
	}

	// Restoring v1 is a new approved version; history is kept.
	if _, err := svc.Restore(ctx, admin, sk.ID, 2); !errors.Is(err, ErrNotApprovable) {
		t.Fatalf("restore a rejected version: %v", err)
	}
	sk, err = svc.Restore(ctx, admin, sk.ID, 1)
	if err != nil || sk.Approved.Version != 4 || sk.Approved.Source != SourceRevert || sk.Approved.Purpose != "Handle refund requests consistently" {
		t.Fatalf("restored %+v %v", sk.Approved, err)
	}
	versions, _ := svc.Versions(ctx, admin.OrgID, sk.ID)
	states := map[int]string{}
	for _, v := range versions {
		states[v.Version] = v.State
	}
	if len(versions) != 4 || states[1] != StateSuperseded || states[2] != StateRejected || states[3] != StateSuperseded || states[4] != StateApproved {
		t.Fatalf("history %v", states)
	}
	var approvedRows int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM skill_versions WHERE skill_id = $1 AND state = 'approved'`, sk.ID).Scan(&approvedRows)
	if approvedRows != 1 {
		t.Fatalf("exactly one approved version, got %d", approvedRows)
	}

	// Archived skills stop reaching agents; other workspaces never see it.
	if _, err := svc.SetArchived(ctx, admin, sk.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Approved(ctx, admin.OrgID, []uuid.UUID{sk.ID}, false); len(got) != 0 {
		t.Fatal("an archived skill must not reach agents")
	}
	if _, err := svc.Get(ctx, otherOrg, sk.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other workspace: %v", err)
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE resource_type = 'skill' AND resource_id = $1`, sk.ID.String()).Scan(&audits)
	if audits < 8 {
		t.Fatalf("every step must be audited, got %d", audits)
	}
}

func TestRenderIsWhatAgentsFollow(t *testing.T) {
	c := refundContent("Handle refunds")
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
	out := c.Render("Refunds", 3)
	for _, want := range []string{`SKILL "Refunds" (v3)`, "1. Find the order", "2. If under $200, file the refund ticket [tool: jira:jira_issue_create]",
		"Refunds over $200 need finance approval", "Approval points (stop and propose", "Expected output: A refund ticket"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
