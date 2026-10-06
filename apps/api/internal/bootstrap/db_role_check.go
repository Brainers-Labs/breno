package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"company-brain/api/internal/config"
	"github.com/jackc/pgx/v5"
)

// rowQuerier is the slice of *pgxpool.Pool the role check needs.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkDBRole reads the connecting role's RLS-relevant attributes and applies
// config.CheckDBRole: an error in production, a WARN otherwise.
func checkDBRole(ctx context.Context, db rowQuerier, env string, log *slog.Logger) error {
	var role string
	var superuser, bypassRLS bool
	if err := db.QueryRow(ctx,
		`SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&role, &superuser, &bypassRLS); err != nil {
		if config.IsProduction(env) {
			return fmt.Errorf("could not verify the database role: %w", err)
		}
		log.Warn("SECURITY: could not verify the database role's RLS attributes", slog.Any("error", err))
		return nil
	}
	warning, err := config.CheckDBRole(env, role, superuser, bypassRLS)
	if err != nil {
		return err
	}
	if warning != "" {
		log.Warn("SECURITY: not production-safe (tolerated because APP_ENV is not production): "+warning, slog.String("env", env))
	}
	return nil
}
