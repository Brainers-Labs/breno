package agentdefs

import (
	"context"
	"encoding/json"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// PGAudit writes agent events to audit_logs (details in after_state).
type PGAudit struct{ pool Pool }

func NewPGAudit(pool Pool) *PGAudit { return &PGAudit{pool: pool} }

func (w *PGAudit) Write(ctx context.Context, orgID, userID uuid.UUID, act string, id uuid.UUID, outcome string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	body, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = w.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,'agent',$5,$6,$7)`, orgID, userID, userID.String(), act, id.String(), outcome, body)
	return err
}
