package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
)

type ConnectorAgent struct{}

func NewConnectorAgent() *ConnectorAgent {
	return &ConnectorAgent{}
}

func (a *ConnectorAgent) Name() string {
	return "ConnectorAgent"
}

func (a *ConnectorAgent) Role() string {
	return "Enterprise Connectors Sync Director"
}

func (a *ConnectorAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	time.Sleep(150 * time.Millisecond)

	outputMap := map[string]interface{}{
		"active_sync_connectors": []string{"Slack", "Notion", "GitHub"},
		"checkpoint_status":      "updated",
		"items_discovered":       34,
	}
	outputBytes, _ := json.Marshal(outputMap)

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    outputBytes,
		DurationMS: 150,
		Cost:       0.010,
	}, nil
}
