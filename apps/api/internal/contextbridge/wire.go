package contextbridge

import (
	"log/slog"

	"company-brain/api/internal/governance/labels"
	"company-brain/api/internal/infrastructure/database/postgres"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	"company-brain/api/internal/workspace"
)

// Wire builds bridge service + handler in one call to keep bootstrap thin.
func Wire(pg *postgres.Client, wsSvc *workspace.Service, enforcer *labels.Enforcer, memory *memoryApp.MemoryEngine, log *slog.Logger) (*Service, *Handler) {
	if log == nil {
		log = slog.Default()
	}
	repo := NewPGRepository(pg.Pool)
	audit := NewPGAuditWriter(pg.Pool)
	var mem MemoryRecaller
	if memory != nil {
		mem = memory
	}
	svc := NewService(repo, wsSvc, enforcer, mem, audit, log)
	return svc, NewHandler(svc)
}
