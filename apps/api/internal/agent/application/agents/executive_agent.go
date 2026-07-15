package agents

import (
	"context"

	"company-brain/api/internal/agent/domain"
)

// ExecutiveAgent decomposes a goal into an ordered execution plan the workflow
// engine can run. It is LLM-backed and honors per-org provider routing.
type ExecutiveAgent struct{ BaseAgent }

func NewExecutiveAgent(resolver LLMResolver) *ExecutiveAgent {
	return &ExecutiveAgent{newBase(
		"ExecutiveAgent",
		"Planner and Coordinator",
		"You are an executive planning agent for an enterprise knowledge platform. "+
			"Decompose the user's goal into a concrete, ordered execution plan. Respond in STRICT JSON: "+
			`{"objective": string, "steps": [{"id": string, "agent": one of ["SearchAgent","DocumentAgent","ComplianceAgent","ConnectorAgent"], "goal": string, "depends_on": [string]}], "risk_level": "Low"|"Medium"|"High", "required_approvals": [string]}. `+
			"Only use the listed agents. Keep the plan minimal and executable.",
		resolver, 900, 0.2, true,
	)}
}

func (a *ExecutiveAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return a.generate(ctx, task, promptFromTask(task))
}
