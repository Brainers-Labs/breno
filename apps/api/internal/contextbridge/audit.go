package contextbridge

import (
	"context"

	"github.com/google/uuid"
)

// PGAuditWriter writes AuditEvents into audit_logs (immutable log, arch §2).
// It uses the same Pool interface as the bridge repo for testability.
type PGAuditWriter struct {
	pool Pool
}

func NewPGAuditWriter(pool Pool) *PGAuditWriter { return &PGAuditWriter{pool: pool} }

func (a *PGAuditWriter) WriteAudit(ctx context.Context, orgID, actorID uuid.UUID, action, resourceType, resourceID, outcome string) error {
	var uid *uuid.UUID
	if actorID != uuid.Nil {
		uid = &actorID
	}
	_, err := a.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		orgID, uid, actorID.String(), action, resourceType, resourceID, outcome)
	return err
}
