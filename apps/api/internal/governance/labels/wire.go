package labels

import (
	"log/slog"

	"company-brain/api/internal/infrastructure/database/postgres"
)

// Wire builds label governance in one call to keep bootstrap thin (<15 LOC).
func Wire(pg *postgres.Client, log *slog.Logger) (*Service, *Enforcer) {
	repo := NewPGRepository(pg.Pool)
	svc := NewService(repo)
	enforcer := NewEnforcer(svc, log)
	return svc, enforcer
}
