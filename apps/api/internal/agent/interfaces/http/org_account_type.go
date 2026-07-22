package http

import (
	"context"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// OrgAccountTypeReader resolves an organization's account_type ("personal" |
// "organization"). ListAgents needs this per-request since shared/types.
// Identity carries only OrganizationID — account_type is not part of the
// request-scoped identity or JWT claims anywhere in this codebase, it lives
// solely in the organizations table.
type OrgAccountTypeReader interface {
	AccountType(ctx context.Context, orgID uuid.UUID) (string, error)
}

// PostgresOrgAccountTypeReader mirrors platform.AuthService.orgEdition's
// exact query (apps/api/internal/application/platform/platform_service.go)
// so "personal" vs "organization" resolves identically everywhere it's
// checked, rather than a second slightly-different query drifting from it.
type PostgresOrgAccountTypeReader struct{ pg *postgres.Client }

func NewPostgresOrgAccountTypeReader(pg *postgres.Client) *PostgresOrgAccountTypeReader {
	return &PostgresOrgAccountTypeReader{pg: pg}
}

func (r *PostgresOrgAccountTypeReader) AccountType(ctx context.Context, orgID uuid.UUID) (string, error) {
	var accountType string
	if err := r.pg.Pool.QueryRow(ctx, `SELECT account_type FROM organizations WHERE id = $1`, orgID).Scan(&accountType); err != nil {
		return "", err
	}
	return accountType, nil
}
