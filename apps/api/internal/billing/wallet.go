// Package billing implements ADR-014's coin wallet: an append-only ledger is
// the source of truth, coin_wallets.balance is a cache kept in sync in the
// same transaction as every ledger insert. Every write is idempotent by
// (org_id, idempotency_key), so a retried webhook or job can never
// double-credit or double-charge.
package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrInsufficientBalance is returned by Debit when the charge would take the
// wallet negative — checked inside the same transaction that would apply the
// debit, so it's race-safe under concurrent spenders.
var ErrInsufficientBalance = errors.New("insufficient coin balance")

type LedgerEntry struct {
	ID             uuid.UUID  `json:"id"`
	Kind           string     `json:"kind"`
	Amount         int64      `json:"amount"`
	IdempotencyKey string     `json:"idempotency_key"`
	Provider       *string    `json:"provider,omitempty"`
	Currency       *string    `json:"currency,omitempty"`
	ChargedMinor   *int64     `json:"charged_minor,omitempty"`
	Reason         string     `json:"reason"`
	CreatedBy      *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Balance returns the wallet's cached balance — 0 for a workspace that has
// never purchased or been granted coins, not an error.
func (s *Service) Balance(ctx context.Context, orgID uuid.UUID) (int64, error) {
	var balance int64
	err := s.pool.QueryRow(ctx, `SELECT balance FROM coin_wallets WHERE org_id = $1`, orgID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return balance, err
}

// Ledger returns the most recent entries for a wallet, newest first.
func (s *Service) Ledger(ctx context.Context, orgID uuid.UUID, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, amount, idempotency_key, provider, currency, charged_minor, reason, created_by, created_at
		FROM coin_ledger WHERE org_id = $1 ORDER BY created_at DESC LIMIT $2`, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LedgerEntry{}
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.Kind, &e.Amount, &e.IdempotencyKey, &e.Provider, &e.Currency, &e.ChargedMinor, &e.Reason, &e.CreatedBy, &e.CreatedAt); err == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

// Purchase credits coins for a completed payment. idempotencyKey is the
// payment provider's own event/reference ID, so a retried webhook delivery
// (both Stripe and Paystack retry on anything but a 2xx) is a safe no-op.
func (s *Service) Purchase(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, provider, currency string, chargedMinor int64) error {
	if coins <= 0 {
		return fmt.Errorf("coins must be positive, got %d", coins)
	}
	return s.apply(ctx, orgID, entry{
		kind: "purchase", amount: coins, idempotencyKey: idempotencyKey,
		provider: &provider, currency: &currency, chargedMinor: &chargedMinor,
	})
}

// Grant credits coins that weren't purchased (a promotion, a support
// credit) — reason and grantedBy are required so the ledger stays
// self-explanatory to an auditor.
func (s *Service) Grant(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string, grantedBy uuid.UUID) error {
	if coins <= 0 {
		return fmt.Errorf("coins must be positive, got %d", coins)
	}
	return s.apply(ctx, orgID, entry{kind: "grant", amount: coins, idempotencyKey: idempotencyKey, reason: reason, createdBy: &grantedBy})
}

// GrantByOperator credits coins on a platform operator's say-so. The ledger's
// created_by points at workspace users, and an operator is not one, so the
// operator is named in the reason instead (and in the portal's own audit).
func (s *Service) GrantByOperator(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error {
	if coins <= 0 {
		return fmt.Errorf("coins must be positive, got %d", coins)
	}
	return s.apply(ctx, orgID, entry{kind: "grant", amount: coins, idempotencyKey: idempotencyKey, reason: reason})
}

// Debit charges a metered usage event. idempotencyKey should be the
// metering event's own idempotency key, so a retried job never charges
// twice. Returns ErrInsufficientBalance rather than letting the wallet go
// negative — the caller decides what a refused charge means for the
// operation it's paying for.
func (s *Service) Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error {
	if coins <= 0 {
		return fmt.Errorf("coins must be positive, got %d", coins)
	}
	return s.apply(ctx, orgID, entry{kind: "usage", amount: -coins, idempotencyKey: idempotencyKey, reason: reason})
}

// Refund credits back a charge that shouldn't have happened (a failed
// operation charged in error, a payment provider refund).
func (s *Service) Refund(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error {
	if coins <= 0 {
		return fmt.Errorf("coins must be positive, got %d", coins)
	}
	return s.apply(ctx, orgID, entry{kind: "refund", amount: coins, idempotencyKey: idempotencyKey, reason: reason})
}

// SandboxBuyBlocked reports whether a workspace is a demo-access sandbox
// (migration 107). A sandbox is a throwaway: it is erased on logout — rows,
// files, graph and the whole wallet — so any coin bought into it is money
// someone paid for coins that are guaranteed to be destroyed. Checkout is
// refused for these workspaces no matter which rail or role is involved. The
// row outlives the workspace deliberately (no foreign key), so the check is
// exactly one SELECT and needs no join to the (long-gone) org.
func (s *Service) SandboxBuyBlocked(ctx context.Context, orgID uuid.UUID) (bool, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM demo_sandboxes WHERE org_id = $1)`, orgID,
	).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

type entry struct {
	kind           string
	amount         int64
	idempotencyKey string
	reason         string
	createdBy      *uuid.UUID
	provider       *string
	currency       *string
	chargedMinor   *int64
}

func (s *Service) apply(ctx context.Context, orgID uuid.UUID, e entry) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed

	if _, err := tx.Exec(ctx, `INSERT INTO coin_wallets (org_id) VALUES ($1) ON CONFLICT (org_id) DO NOTHING`, orgID); err != nil {
		return err
	}
	var current int64
	if err := tx.QueryRow(ctx, `SELECT balance FROM coin_wallets WHERE org_id = $1 FOR UPDATE`, orgID).Scan(&current); err != nil {
		return err
	}
	next := current + e.amount
	if next < 0 {
		return ErrInsufficientBalance
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO coin_ledger (org_id, kind, amount, idempotency_key, provider, currency, charged_minor, reason, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (org_id, idempotency_key) DO NOTHING`,
		orgID, e.kind, e.amount, e.idempotencyKey, e.provider, e.currency, e.chargedMinor, e.reason, e.createdBy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Already applied by an earlier delivery of the same event —
		// idempotent no-op; the deferred Rollback discards this empty tx.
		return nil
	}

	if _, err := tx.Exec(ctx, `UPDATE coin_wallets SET balance = $1, updated_at = now() WHERE org_id = $2`, next, orgID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UserEmail looks up a user's email for the payment provider's checkout
// (Paystack requires one; Stripe Checkout collects it itself).
func (s *Service) UserEmail(ctx context.Context, userID uuid.UUID) (string, error) {
	var email string
	err := s.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email)
	return email, err
}
