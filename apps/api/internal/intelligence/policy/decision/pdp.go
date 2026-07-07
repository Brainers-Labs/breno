package decision

import (
	"context"
	"strings"

	"company-brain/api/internal/intelligence/policy/domain"
)

type PolicyDecisionPoint struct{}

func NewPDP() *PolicyDecisionPoint {
	return &PolicyDecisionPoint{}
}

func (pdp *PolicyDecisionPoint) Decide(ctx context.Context, policies []*domain.Policy, userRole, location, classification string, payload string) domain.EvaluationResult {
	risk := 0
	decision := "Permit"
	var reasons []string

	// Enforce ABAC Clearance Restrictions
	if classification == "Confidential" && userRole != "Admin" && userRole != "Legal" {
		risk += 40
		reasons = append(reasons, "User role is not authorized for Confidential assets")
	}

	// Geographic Data Residency checks (e.g. EU data restricted to EU locations)
	if strings.Contains(payload, "EU-SECRET") && location != "EU" {
		risk += 50
		reasons = append(reasons, "EU data residency violation")
	}

	// Determine Decision matching threshold boundaries
	if risk >= 80 {
		decision = "Deny"
	} else if risk >= 30 {
		decision = "Redact"
	}

	explanation := "Permitted all checks."
	if len(reasons) > 0 {
		explanation = strings.Join(reasons, "; ")
	}

	return domain.EvaluationResult{
		RiskScore:   risk,
		Decision:    decision,
		Explanation: explanation,
	}
}
