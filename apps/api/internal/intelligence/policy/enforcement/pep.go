package enforcement

import (
	"context"
	"fmt"

	"company-brain/api/internal/intelligence/policy/administration"
	"company-brain/api/internal/intelligence/policy/decision"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PolicyEnforcementPoint struct {
	pap  *administration.PolicyAdministrationPoint
	pdp  *decision.PolicyDecisionPoint
	pool *pgxpool.Pool
}

func NewPEP(pap *administration.PolicyAdministrationPoint, pdp *decision.PolicyDecisionPoint, pool *pgxpool.Pool) *PolicyEnforcementPoint {
	return &PolicyEnforcementPoint{
		pap:  pap,
		pdp:  pdp,
		pool: pool,
	}
}

func (pep *PolicyEnforcementPoint) Enforce(ctx context.Context, orgID, userID uuid.UUID, userRole, location, classification string, action string, payload string) (string, error) {
	policies, err := pep.pap.ListActivePolicies(ctx, orgID)
	if err != nil {
		return payload, err
	}

	res := pep.pdp.Decide(ctx, policies, userRole, location, classification, payload)

	// Log audit trace to SQL compliance_audits table
	auditID := uuid.New()
	q := `INSERT INTO compliance_audits (id, org_id, user_id, action, risk_score, decision, explanation)
	      VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, _ = pep.pool.Exec(ctx, q, auditID, orgID, userID, action, res.RiskScore, res.Decision, res.Explanation)

	if res.Decision == "Deny" {
		// Log to violations incident table
		qV := `INSERT INTO policy_violations (id, audit_id, org_id, details) VALUES ($1, $2, $3, $4)`
		_, _ = pep.pool.Exec(ctx, qV, uuid.New(), auditID, orgID, []byte(`{"risk":true}`))
		return "", fmt.Errorf("action blocked by policy engine: %s", res.Explanation)
	}

	if res.Decision == "Redact" {
		return "[REDACTED] due to risk policies", nil
	}

	return payload, nil
}
