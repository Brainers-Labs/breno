package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
)

type ExecutiveAgent struct{}

func NewExecutiveAgent() *ExecutiveAgent {
	return &ExecutiveAgent{}
}

func (a *ExecutiveAgent) Name() string {
	return "ExecutiveAgent"
}

func (a *ExecutiveAgent) Role() string {
	return "Planner and Coordinator"
}

func (a *ExecutiveAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	// Simulated cognitive planning
	time.Sleep(100 * time.Millisecond)

	outputMap := map[string]interface{}{
		"plan": []string{
			"Inspect request context",
			"Analyze semantic goal: " + task.Goal,
			"Delegate execution tasks",
			"Aggregate results",
		},
		"status": "plan_formulated",
	}
	outputBytes, _ := json.Marshal(outputMap)

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    outputBytes,
		DurationMS: 100,
		Cost:       0.015, // estimated API cost
	}, nil
}
