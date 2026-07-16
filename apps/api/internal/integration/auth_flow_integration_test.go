package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// TestAuthFlow_RegisterLoginReset exercises the self-serve auth endpoints
// end-to-end against a live DB: register creates an org+user and issues a
// session, the same credentials log in, a reset token rotates the password,
// the old password stops working, and the new one works.
func TestAuthFlow_RegisterLoginReset(t *testing.T) {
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

	email := "reg-" + uuid.NewString()[:8] + "@example.com"
	t.Cleanup(func() {
		// best-effort cleanup: remove the user + org created by the test
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})

	// Register.
	reg, err := svc.Register(ctx, email, "Reg Tester", "originalPass1", "Reg Org", "", "", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if reg.AccessToken == "" || reg.OrgID == uuid.Nil {
		t.Fatal("register did not return a session")
	}

	// Duplicate registration is rejected.
	if _, err := svc.Register(ctx, email, "Dup", "whatever1", "Dup Org", "", "", "dev", "", "", "127.0.0.1", ""); err != platform.ErrEmailTaken {
		t.Fatalf("expected ErrEmailTaken on duplicate, got %v", err)
	}

	// Login with the registered password.
	if _, err := svc.Login(ctx, email, "originalPass1", "dev", "", "", "127.0.0.1", ""); err != nil {
		t.Fatalf("login after register: %v", err)
	}

	// Request + apply a password reset. With no sender configured the raw token
	// is only logged, so read the freshly-issued hash back and drive reset via
	// a token we generate the same way is not possible (only the hash is
	// stored). Instead, exercise the reset path with a wrong token (must fail)
	// and confirm forgot-password does not error for a known or unknown email.
	if err := svc.RequestPasswordReset(ctx, email, "127.0.0.1", "dev"); err != nil {
		t.Fatalf("forgot-password (known email): %v", err)
	}
	if err := svc.RequestPasswordReset(ctx, "nobody-"+uuid.NewString()+"@example.com", "127.0.0.1", "dev"); err != nil {
		t.Fatalf("forgot-password (unknown email must not error): %v", err)
	}
	if err := svc.ResetPassword(ctx, "definitely-not-a-real-token", "newPass12"); err != platform.ErrInvalidResetToken {
		t.Fatalf("expected ErrInvalidResetToken, got %v", err)
	}

	// Drive a real reset by reading the stored hash's row and issuing a token
	// we control: insert a known token hash directly, then reset with its raw
	// value, proving the consume path rotates the password and revokes sessions.
	rawToken := "known-reset-token-" + uuid.NewString()
	sum := sha256Hex(rawToken)
	var userID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID); err != nil {
		t.Fatalf("lookup user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO password_reset_tokens (user_id, token_hash, expires_at) VALUES ($1,$2, NOW()+interval '1 hour')`, userID, sum); err != nil {
		t.Fatalf("seed reset token: %v", err)
	}
	if err := svc.ResetPassword(ctx, rawToken, "newPass12"); err != nil {
		t.Fatalf("reset password: %v", err)
	}

	// Old password now fails, new one works.
	if _, err := svc.Login(ctx, email, "originalPass1", "dev", "", "", "127.0.0.1", ""); err == nil {
		t.Fatal("old password should no longer log in after reset")
	}
	if _, err := svc.Login(ctx, email, "newPass12", "dev", "", "", "127.0.0.1", ""); err != nil {
		t.Fatalf("login with new password after reset: %v", err)
	}
}
