package actions

import (
	"context"
	"encoding/json"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// PGAuditWriter writes immutable AuditEvents per action act (like bridge audit).
// details (risk, policy decision, agent, approval) land in after_state.
type PGAuditWriter struct {
	pool Pool
}

func NewPGAuditWriter(pool Pool) *PGAuditWriter { return &PGAuditWriter{pool: pool} }

func (a *PGAuditWriter) WriteAudit(ctx context.Context, workspaceID, actorID uuid.UUID, act, resourceID, outcome string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, workspaceID)
	var uid *uuid.UUID
	if actorID != uuid.Nil {
		uid = &actorID
	}
	var state []byte
	if len(details) > 0 {
		var err error
		if state, err = json.Marshal(details); err != nil {
			return err
		}
	}
	_, err := a.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		workspaceID, uid, actorID.String(), act, "action", resourceID, outcome, state)
	return err
}
