package events

import (
	"context"
	"encoding/json"
	"fmt"

	"company-brain/api/internal/domain/graph"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
)

type GraphAndMemoryProjections struct {
	graphRepo graph.Repository
	memEngine *memoryApp.MemoryEngine
}

func NewGraphAndMemoryProjections(graphRepo graph.Repository, memEngine *memoryApp.MemoryEngine) *GraphAndMemoryProjections {
	return &GraphAndMemoryProjections{
		graphRepo: graphRepo,
		memEngine: memEngine,
	}
}

func (p *GraphAndMemoryProjections) ProjectUserActive(ctx context.Context, event *CloudEvent) error {
	var data map[string]interface{}
	bytesVal, _ := json.Marshal(event.Data)
	_ = json.Unmarshal(bytesVal, &data)

	userID, _ := data["user_id"].(string)
	if userID == "" {
		return fmt.Errorf("user_id not found in event payload")
	}
	return nil
}

func (p *GraphAndMemoryProjections) ProjectDecisionApproved(ctx context.Context, event *CloudEvent) error {
	return nil
}

func (p *GraphAndMemoryProjections) ProjectWorkflowCompleted(ctx context.Context, event *CloudEvent) error {
	return nil
}
