package platformadmin

import (
	"context"
	"errors"
	"fmt"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// These are the only writes that touch a workspace, and they go through the
// API's ordinary pool scoped to that one workspace, not through the read-only
// platform role.

// ErrNoWorkspace is returned when the workspace does not exist.
var ErrNoWorkspace = errors.New("no such workspace")

// SetSuspended suspends or reactivates a workspace. A suspended workspace's
// members are refused by the API's authentication until it is reactivated.
func (s *Service) SetSuspended(ctx context.Context, orgID uuid.UUID, suspended bool, reason string) error {
	if s.main == nil {
		return ErrNotConfigured
	}
	ctx = postgres.WithOrgID(ctx, orgID)
	var tag int64
	if suspended {
		t, err := s.main.Exec(ctx, `UPDATE organizations SET suspended_at = COALESCE(suspended_at, now()), suspended_reason = $2 WHERE id = $1 AND deleted_at IS NULL`, orgID, reason)
		if err != nil {
			return err
		}
		tag = t.RowsAffected()
	} else {
		t, err := s.main.Exec(ctx, `UPDATE organizations SET suspended_at = NULL, suspended_reason = NULL WHERE id = $1 AND deleted_at IS NULL`, orgID)
		if err != nil {
			return err
		}
		tag = t.RowsAffected()
	}
	if tag == 0 {
		return ErrNoWorkspace
	}
	return nil
}

// GrantCoins credits a workspace's wallet with a reason and an operator, through
// the same append-only ledger and idempotency as every other credit.
func (s *Service) GrantCoins(ctx context.Context, orgID uuid.UUID, coins int64, reason, adminEmail, key string) error {
	if s.billing == nil || s.main == nil {
		return ErrNotConfigured
	}
	if coins <= 0 || coins > 1_000_000 {
		return fmt.Errorf("coins must be between 1 and 1,000,000")
	}
	ctx = postgres.WithOrgID(ctx, orgID)
	return s.billing.GrantByOperator(ctx, orgID, coins, "operator_"+key, fmt.Sprintf("[%s] %s", adminEmail, reason))
}
