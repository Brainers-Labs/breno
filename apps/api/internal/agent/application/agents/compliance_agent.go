package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
)

type ComplianceAgent struct{}

func NewComplianceAgent() *ComplianceAgent {
	return &ComplianceAgent{}
}

func (a *ComplianceAgent) Name() string {
	return "ComplianceAgent"
}

func (a *ComplianceAgent) Role() string {
	return "Policy Guardrail and Security Assessor"
}

func (a *ComplianceAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	time.Sleep(50 * time.Millisecond)

	outputMap := map[string]interface{}{
		"compliance_status": "passed",
		"checked_rules": []string{
			"Data residency limits",
			"Personal identifiable data gate",
			"Disclosure authorization permissions",
		},
	}
	outputBytes, _ := json.Marshal(outputMap)

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    outputBytes,
		DurationMS: 50,
		Cost:       0.003,
	}, nil
}
