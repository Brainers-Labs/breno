package integration

import (
	"context"
	"os"
	"testing"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/billing"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

// TestRegisterGrantsStarterCoins exercises the actual Register path (real
// AuthService, real Postgres) with billing wired, proving a brand-new
// workspace's wallet really has the starter grant — not just that
// AuthService.SetBilling exists.
func TestRegisterGrantsStarterCoins(t *testing.T) {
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
	billingSvc := billing.NewService(pool)
	svc.SetBilling(billingSvc)
	ctx := context.Background()

	email := "starter-" + uuid.NewString()[:8] + "@example.com"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
	})

	reg, err := svc.Register(ctx, email, "Starter Tester", "originalPass1", "Starter Org", "", "dev", "", "", "127.0.0.1", "")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	balance, err := billingSvc.Balance(ctx, reg.OrgID)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance != 100 {
		t.Fatalf("new workspace balance = %d, want 100 starter coins", balance)
	}

	ledger, err := billingSvc.Ledger(ctx, reg.OrgID, 10)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(ledger) != 1 || ledger[0].Kind != "grant" || ledger[0].Reason != "starter coins" {
		t.Fatalf("expected exactly one 'starter coins' grant entry, got %+v", ledger)
	}

	// A second Register attempt for the same email is rejected before any
	// org is created, so it must never grant a second batch of coins.
	if _, err := svc.Register(ctx, email, "Dup", "whatever1", "Dup Org", "", "dev", "", "", "127.0.0.1", ""); err != platform.ErrEmailTaken {
		t.Fatalf("expected ErrEmailTaken on duplicate, got %v", err)
	}
	balance, err = billingSvc.Balance(ctx, reg.OrgID)
	if err != nil {
		t.Fatalf("balance after duplicate attempt: %v", err)
	}
	if balance != 100 {
		t.Fatalf("balance after a rejected duplicate registration = %d, want unchanged at 100", balance)
	}
}
