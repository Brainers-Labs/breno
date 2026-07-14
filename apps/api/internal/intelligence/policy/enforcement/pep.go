package enforcement

import (
	"context"
	"fmt"

	"company-brain/api/internal/infrastructure/database/postgres"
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

// OrgComplianceRate returns the fraction (0..1) of the org's logged policy
// evaluations that were not denied, from the compliance_audits table. The org
// is taken from the request context (fail-closed to 0 when absent). An org with
// no evaluations returns 0 — an honest "not yet measured" rather than a
// fabricated constant. Feeds the graph health score's compliance_rate metric.
func (pep *PolicyEnforcementPoint) OrgComplianceRate(ctx context.Context) (float64, error) {
	org, ok := postgres.OrgIDFromContext(ctx)
	if !ok {
		return 0, nil
	}

	q := `
		SELECT COALESCE(
		    COUNT(*) FILTER (WHERE decision <> 'Deny')::float / NULLIF(COUNT(*), 0),
		    0)
		FROM compliance_audits
		WHERE org_id = $1`

	var rate float64
	if err := pep.pool.QueryRow(ctx, q, org).Scan(&rate); err != nil {
		return 0, err
	}
	return rate, nil
}
