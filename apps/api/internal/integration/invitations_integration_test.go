package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

// TestInvitations_EmailAndLinkFlows exercises PE Phase B end-to-end against a
// live DB: an admin's email invite is accepted only by its addressee (and
// refused for anyone else), and a link invite becomes a membership only after an
// admin approves the requester.
func TestInvitations_EmailAndLinkFlows(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}
	jwt, err := security.NewJWTProvider("test-secret-at-least-32-chars-long-xxxxx")
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	auth := platform.NewAuthService(client, jwt, security.NewPasswordHasher())
	inv := platform.NewInvitationService(client)
	ctx := context.Background()

	suffix := uuid.NewString()[:8]
	adminEmail := "admin-" + suffix + "@example.com"
	bobEmail := "bob-" + suffix + "@example.com"
	carolEmail := "carol-" + suffix + "@example.com"
	daveEmail := "dave-" + suffix + "@example.com"
	emails := []string{adminEmail, bobEmail, carolEmail, daveEmail}

	t.Cleanup(func() {
		for _, e := range emails {
			var uid uuid.UUID
			if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, e).Scan(&uid); err == nil {
				_, _ = pool.Exec(ctx, `DELETE FROM org_invitations WHERE invited_by = $1 OR requested_by = $1 OR accepted_by = $1`, uid)
				_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE user_id = $1`, uid)
				_, _ = pool.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, uid)
			}
		}
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = ANY($1)`, emails)
	})

	admin, err := auth.Register(ctx, adminEmail, "Admin", "password123", "Acme", "organization", "", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("register admin: %v", err)
	}
	bob, _ := auth.Register(ctx, bobEmail, "Bob", "password123", "", "personal", "", "dev", "", "", "127.0.0.1", "")
	carol, _ := auth.Register(ctx, carolEmail, "Carol", "password123", "", "personal", "", "dev", "", "", "127.0.0.1", "")
	dave, _ := auth.Register(ctx, daveEmail, "Dave", "password123", "", "personal", "", "dev", "", "", "127.0.0.1", "")
	orgID := admin.OrgID

	isMember := func(uid uuid.UUID) bool {
		var ok bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_members WHERE org_id=$1 AND user_id=$2 AND deleted_at IS NULL)`, orgID, uid).Scan(&ok)
		return ok
	}

	// --- Email invite: token is never surfaced to the admin ---
	throwaway, err := inv.CreateInvitation(ctx, orgID, admin.UserID, "email", "throwaway-"+suffix+"@example.com", "Standard User")
	if err != nil {
		t.Fatalf("create email invite: %v", err)
	}
	if throwaway.Token != "" {
		t.Fatal("email invite must not surface its token to the admin")
	}

	// Seed bob's email invite with a known token (the service hides email tokens,
	// so we insert the row directly to drive accept — same shape the service uses).
	rawToken := uuid.NewString() + uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO org_invitations (org_id, invite_type, email, role, token_hash, invited_by, expires_at)
		VALUES ($1, 'email', $2, 'Standard User', $3, $4, $5)`,
		orgID, bobEmail, sha256Hex(rawToken), admin.UserID, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("seed bob invite: %v", err)
	}

	// Wrong recipient is refused; addressee is accepted.
	if _, err := inv.AcceptInvitation(ctx, rawToken, carol.UserID); err != platform.ErrInvitationEmailMismatch {
		t.Fatalf("expected email mismatch for carol, got %v", err)
	}
	if isMember(carol.UserID) {
		t.Fatal("carol must not have joined via bob's invite")
	}
	if _, err := inv.AcceptInvitation(ctx, rawToken, bob.UserID); err != nil {
		t.Fatalf("bob accept: %v", err)
	}
	if !isMember(bob.UserID) {
		t.Fatal("bob should be a member after accepting")
	}

	// Re-inviting an existing member is refused.
	if _, err := inv.CreateInvitation(ctx, orgID, admin.UserID, "email", bobEmail, "Standard User"); err != platform.ErrAlreadyMember {
		t.Fatalf("expected ErrAlreadyMember re-inviting bob, got %v", err)
	}

	// --- Link invite: request then admin approval ---
	linkInv, err := inv.CreateInvitation(ctx, orgID, admin.UserID, "link", "", "Standard User")
	if err != nil {
		t.Fatalf("create link invite: %v", err)
	}
	if linkInv.Token == "" {
		t.Fatal("link invite must return a token for the share URL")
	}
	if _, err := inv.RequestToJoin(ctx, linkInv.Token, dave.UserID); err != nil {
		t.Fatalf("dave request: %v", err)
	}
	if isMember(dave.UserID) {
		t.Fatal("dave must not be a member before approval")
	}
	inviteID := uuid.MustParse(linkInv.ID)
	if err := inv.ApproveRequest(ctx, orgID, inviteID); err != nil {
		t.Fatalf("approve dave: %v", err)
	}
	if !isMember(dave.UserID) {
		t.Fatal("dave should be a member after approval")
	}
	// Re-approving a resolved request is refused.
	if err := inv.ApproveRequest(ctx, orgID, inviteID); err != platform.ErrInvitationNotFound {
		t.Fatalf("expected ErrInvitationNotFound re-approving, got %v", err)
	}
}
