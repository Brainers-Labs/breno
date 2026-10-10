package billing

import (
	"context"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Against Postgres (TEST_PG_DSN: a throwaway database with every migration),
// mirroring internal/push/integration_test.go's setup pattern.
//
// The pool carries the API's tenant-scoping hook. coin_wallets and coin_ledger
// are the billing tables the tenant policies leave alone on purpose (see
// rlsExempt in the postgres package): the payment provider's webhook arrives
// with no session at all, so a policy keyed on the current workspace would
// reject the very event that funds the wallet. The hook is here because the
// wallet is not the only table a wallet test touches.

func setupWallet(t *testing.T) (*Service, *pgxpool.Pool, uuid.UUID) {
	t.Helper()
	pool := postgrestest.Pool(t)

	orgID := uuid.New()
	if _, err := pool.Exec(context.Background(), `INSERT INTO organizations (id, name) VALUES ($1, 'Billing Test Org')`, orgID); err != nil {
		t.Fatal(err)
	}
	return NewService(pool), pool, orgID
}

func TestBalanceIsZeroForANewWorkspace(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	balance, err := svc.Balance(context.Background(), orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 0 {
		t.Fatalf("expected 0, got %d", balance)
	}
}

func TestPurchaseCreditsTheWallet(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()

	if err := svc.Purchase(ctx, orgID, 500, "stripe_evt_1", "stripe", "usd", 500); err != nil {
		t.Fatal(err)
	}
	balance, err := svc.Balance(ctx, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 500 {
		t.Fatalf("balance = %d, want 500", balance)
	}
}

func TestPurchaseIsIdempotentOnRetriedWebhook(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := svc.Purchase(ctx, orgID, 500, "stripe_evt_dup", "stripe", "usd", 500); err != nil {
			t.Fatal(err)
		}
	}
	balance, err := svc.Balance(ctx, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 500 {
		t.Fatalf("a webhook retried 3x must credit coins exactly once: balance = %d, want 500", balance)
	}

	ledger, err := svc.Ledger(ctx, orgID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger) != 1 {
		t.Fatalf("expected exactly one ledger row for the deduplicated purchase, got %d", len(ledger))
	}
}

func TestDebitRefusesToGoNegative(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()

	if err := svc.Purchase(ctx, orgID, 100, "p1", "stripe", "usd", 100); err != nil {
		t.Fatal(err)
	}
	if err := svc.Debit(ctx, orgID, 150, "usage_1", "agent run"); err != ErrInsufficientBalance {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}
	balance, err := svc.Balance(ctx, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 100 {
		t.Fatalf("a refused debit must not change the balance: got %d, want 100", balance)
	}
}

func TestDebitThenRefundRoundTrips(t *testing.T) {
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()

	if err := svc.Purchase(ctx, orgID, 100, "p1", "stripe", "usd", 100); err != nil {
		t.Fatal(err)
	}
	if err := svc.Debit(ctx, orgID, 30, "usage_1", "an answer"); err != nil {
		t.Fatal(err)
	}
	balance, _ := svc.Balance(ctx, orgID)
	if balance != 70 {
		t.Fatalf("balance after debit = %d, want 70", balance)
	}
	if err := svc.Refund(ctx, orgID, 30, "refund_1", "operation failed after charging"); err != nil {
		t.Fatal(err)
	}
	balance, _ = svc.Balance(ctx, orgID)
	if balance != 100 {
		t.Fatalf("balance after refund = %d, want 100", balance)
	}
}

func TestGrantRecordsWhoGrantedIt(t *testing.T) {
	svc, pool, orgID := setupWallet(t)
	ctx := context.Background()

	granter := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`, granter, granter.String()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Grant(ctx, orgID, 200, "grant_1", "starter coins", granter); err != nil {
		t.Fatal(err)
	}
	ledger, err := svc.Ledger(ctx, orgID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger) != 1 || ledger[0].CreatedBy == nil || *ledger[0].CreatedBy != granter {
		t.Fatalf("expected the grant to record its granter, got %+v", ledger)
	}
	if ledger[0].Reason != "starter coins" {
		t.Fatalf("reason = %q", ledger[0].Reason)
	}
}

func TestConcurrentDebitsNeverOverspendTheWallet(t *testing.T) {
	// The FOR UPDATE row lock in apply() is what makes this safe — without
	// it, two concurrent debits could both read the same starting balance
	// and both succeed, overspending the wallet.
	svc, _, orgID := setupWallet(t)
	ctx := context.Background()
	if err := svc.Purchase(ctx, orgID, 100, "p1", "stripe", "usd", 100); err != nil {
		t.Fatal(err)
	}

	const attempts = 20
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		go func(i int) {
			results <- svc.Debit(ctx, orgID, 10, uuid.New().String(), "concurrent usage")
			_ = i
		}(i)
	}
	succeeded := 0
	for i := 0; i < attempts; i++ {
		if err := <-results; err == nil {
			succeeded++
		} else if err != ErrInsufficientBalance {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if succeeded != 10 {
		t.Fatalf("expected exactly 10 of 20 debits of 10 coins each to succeed against a 100-coin balance, got %d", succeeded)
	}
	balance, err := svc.Balance(ctx, orgID)
	if err != nil {
		t.Fatal(err)
	}
	if balance != 0 {
		t.Fatalf("final balance = %d, want exactly 0 (never negative, never left over)", balance)
	}
}
