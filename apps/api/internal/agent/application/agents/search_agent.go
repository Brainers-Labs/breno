package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
)

type SearchAgent struct{}

func NewSearchAgent() *SearchAgent {
	return &SearchAgent{}
}

func (a *SearchAgent) Name() string {
	return "SearchAgent"
}

func (a *SearchAgent) Role() string {
	return "RAG Retriever and Knowledge Combiner"
}

func (a *SearchAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	time.Sleep(80 * time.Millisecond)

	outputMap := map[string]interface{}{
		"retrieved_nodes": 5,
		"confidence":      0.94,
		"source_layer":    "long_term",
	}
	outputBytes, _ := json.Marshal(outputMap)

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    outputBytes,
		DurationMS: 80,
		Cost:       0.005,
	}, nil
}
