package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
)

type DocumentAgent struct{}

func NewDocumentAgent() *DocumentAgent {
	return &DocumentAgent{}
}

func (a *DocumentAgent) Name() string {
	return "DocumentAgent"
}

func (a *DocumentAgent) Role() string {
	return "Document Ingestion & Chunking Parser"
}

func (a *DocumentAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	time.Sleep(120 * time.Millisecond)

	outputMap := map[string]interface{}{
		"ingestion_status": "success",
		"parsed_chunks":    12,
		"entities_found":   8,
	}
	outputBytes, _ := json.Marshal(outputMap)

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    outputBytes,
		DurationMS: 120,
		Cost:       0.008,
	}, nil
}
