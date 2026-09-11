package actions

import (
	"context"

	"github.com/google/uuid"
)

// PGAuditWriter writes immutable AuditEvents per action act (like bridge audit).
type PGAuditWriter struct {
	pool Pool
}

func NewPGAuditWriter(pool Pool) *PGAuditWriter { return &PGAuditWriter{pool: pool} }

func (a *PGAuditWriter) WriteAudit(ctx context.Context, workspaceID, actorID uuid.UUID, act, resourceID, outcome string) error {
	var uid *uuid.UUID
	if actorID != uuid.Nil {
		uid = &actorID
	}
	_, err := a.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		workspaceID, uid, actorID.String(), act, "action", resourceID, outcome)
	return err
}
