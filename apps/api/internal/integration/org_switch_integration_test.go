package integration

import (
	"context"
	"os"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

// TestOrgSwitch_MultiOrgLifecycle exercises PE Phase A end-to-end against a live
// DB: register (one active org) → create a second org (switches into it) → list
// shows both with the right active flag → switch back persists → switching into
// a non-member org is refused → a later login resolves to the last active org.
func TestOrgSwitch_MultiOrgLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}

	jwt, err := security.NewJWTProvider("test-secret-at-least-32-chars-long-xxxxx")
	if err != nil {
		t.Fatalf("jwt provider: %v", err)
	}
	svc := platform.NewAuthService(client, jwt, security.NewPasswordHasher())
	ctx := context.Background()

	email := "switch-" + uuid.NewString()[:8] + "@example.com"
	t.Cleanup(func() {
		// Remove memberships + orgs + user the test created (best effort).
		var uid uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&uid); err == nil {
			_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE user_id = $1`, uid)
			_, _ = pool.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, uid)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})

	// Register — one workspace (Solo plan), owned by the user and active.
	reg, err := svc.Register(ctx, email, "Switch Tester", "originalPass1", "", "", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.UserID
	personalOrg := reg.OrgID

	orgs, err := svc.ListMyOrganizations(ctx, userID)
	if err != nil {
		t.Fatalf("list after register: %v", err)
	}
	if len(orgs) != 1 || !orgs[0].IsActive || orgs[0].Plan != "solo" || orgs[0].Role != "owner" || orgs[0].MemberCount != 1 {
		t.Fatalf("expected one active solo workspace owned by the user, got %+v", orgs)
	}
	if orgs[0].Name != "Switch Tester's workspace" {
		t.Fatalf("expected default workspace name, got %q", orgs[0].Name)
	}

	// Create a second workspace on the Team plan — this switches into it as owner.
	created, err := svc.CreateOrganizationForUser(ctx, userID, "Acme Inc", "team", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	if created.Plan != "team" || created.Role != "owner" {
		t.Fatalf("expected team/owner session, got plan=%s role=%s", created.Plan, created.Role)
	}
	acmeOrg := created.OrgID

	orgs, err = svc.ListMyOrganizations(ctx, userID)
	if err != nil {
		t.Fatalf("list after create: %v", err)
	}
	if len(orgs) != 2 {
		t.Fatalf("expected two orgs, got %d", len(orgs))
	}
	for _, o := range orgs {
		if o.OrgID == acmeOrg.String() && !o.IsActive {
			t.Fatalf("newly created org should be active: %+v", o)
		}
		if o.OrgID == personalOrg.String() && o.IsActive {
			t.Fatalf("personal org should no longer be active: %+v", o)
		}
	}

	// Switch back to the personal org — session edition follows, choice persists.
	sw, err := svc.SwitchOrganization(ctx, userID, personalOrg, "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("switch to personal: %v", err)
	}
	if sw.Plan != "solo" || sw.OrgID != personalOrg {
		t.Fatalf("switch did not land on personal org: %+v", sw)
	}

	// Switching into an org the user does not belong to is refused.
	if _, err := svc.SwitchOrganization(ctx, userID, uuid.New(), "dev", "", "", "127.0.0.1", ""); err != platform.ErrNotAMember {
		t.Fatalf("expected ErrNotAMember switching into a foreign org, got %v", err)
	}

	// A fresh login resolves to the last active org (the personal one).
	login, err := svc.Login(ctx, email, "originalPass1", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if login.OrgID != personalOrg {
		t.Fatalf("login should resolve to last active (personal) org, got %s", login.OrgID)
	}
}
