package agents

import (
	"context"

	"company-brain/api/internal/agent/domain"
)

// ComplianceAgent assesses a goal against policy and regulatory concerns.
type ComplianceAgent struct{ BaseAgent }

func NewComplianceAgent(resolver LLMResolver) *ComplianceAgent {
	return &ComplianceAgent{newBase(
		"ComplianceAgent",
		"Policy and Compliance Analyst",
		"You are a compliance and policy analysis agent. Assess the goal against common enterprise policy and "+
			"regulatory concerns (data privacy, retention, access control, GDPR/CCPA, security). Respond with: a clear "+
			"recommendation (ALLOW, FLAG, or DENY), the specific risks identified, and a short rationale.",
		resolver, 700, 0.1, false,
	)}
}

func (a *ComplianceAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return a.generate(ctx, task, promptFromTask(task))
}
