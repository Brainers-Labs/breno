package approvals

import (
	"context"
	"encoding/json"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// PGAudit writes approval events to audit_logs; after_state carries the
// approval, its subject, risk, agent and the policy decision.
type PGAudit struct{ pool Pool }

func NewPGAudit(pool Pool) *PGAudit { return &PGAudit{pool: pool} }

func (w *PGAudit) Write(ctx context.Context, orgID uuid.UUID, userID *uuid.UUID, act string, a *Approval, outcome string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	state := map[string]any{
		"approval_id":     a.ID,
		"subject_type":    a.SubjectType,
		"subject_id":      a.SubjectID,
		"risk":            a.Risk,
		"status":          a.Status,
		"requested_by":    a.RequestedBy,
		"agent_id":        a.AgentDefinitionID,
		"agent_version":   a.AgentVersion,
		"policy_decision": json.RawMessage(jsonOr(a.PolicyDecision, "{}")),
	}
	for k, v := range details {
		state[k] = v
	}
	body, err := json.Marshal(state)
	if err != nil {
		return err
	}
	actor := "system"
	if userID != nil {
		actor = userID.String()
	}
	_, err = w.pool.Exec(ctx, `
		INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,'approval',$5,$6,$7)`,
		orgID, userID, actor, act, a.ID.String(), outcome, body)
	return err
}
