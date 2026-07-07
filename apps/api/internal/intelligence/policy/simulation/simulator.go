package simulation

import (
	"context"

	"company-brain/api/internal/intelligence/policy/decision"
	"company-brain/api/internal/intelligence/policy/domain"
)

type PolicySimulator struct {
	pdp *decision.PolicyDecisionPoint
}

func NewPolicySimulator(pdp *decision.PolicyDecisionPoint) *PolicySimulator {
	return &PolicySimulator{pdp: pdp}
}

func (s *PolicySimulator) Simulate(ctx context.Context, policies []*domain.Policy, userRole, location, classification string, payload string) domain.EvaluationResult {
	// Call PDP but do not commit any audit database transactions
	return s.pdp.Decide(ctx, policies, userRole, location, classification, payload)
}
