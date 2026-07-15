package agents

import (
	"context"
	"encoding/json"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
	"github.com/google/uuid"
)

// LLMResolver returns the ModelProvider an agent should use for a given org,
// honoring the per-org provider registry and per-agent routing. Implemented by
// internal/ai/llmrouter.Resolver.
type LLMResolver interface {
	For(ctx context.Context, orgID uuid.UUID, agentName string) providers.ModelProvider
}

// Tool is a capability an agent can invoke during a run (RAG search, graph
// query, etc.). Args and the return are JSON so the LLM can drive them.
type Tool interface {
	Name() string
	Description() string
	Run(ctx context.Context, orgID uuid.UUID, args json.RawMessage) (json.RawMessage, error)
}

// Retriever gathers org-scoped context text for deterministic prompt
// augmentation (retrieve → ground → generate). Implemented by the tools
// package (knowledge_search, graph_search, list_documents).
type Retriever interface {
	Name() string
	Gather(ctx context.Context, orgID uuid.UUID, query string, limit int) (string, error)
}

// BaseAgent gives every real agent a resolved-per-org LLM, standard prompt
// plumbing, and token/cost accounting. Concrete agents embed it and set their
// system prompt + build a user prompt from the task.
type BaseAgent struct {
	name         string
	role         string
	systemPrompt string
	resolver     LLMResolver
	maxTokens    int
	temperature  float64
	jsonMode     bool
}

func newBase(name, role, systemPrompt string, resolver LLMResolver, maxTokens int, temperature float64, jsonMode bool) BaseAgent {
	if maxTokens == 0 {
		maxTokens = 800
	}
	return BaseAgent{name: name, role: role, systemPrompt: systemPrompt, resolver: resolver, maxTokens: maxTokens, temperature: temperature, jsonMode: jsonMode}
}

func (a *BaseAgent) Name() string { return a.name }
func (a *BaseAgent) Role() string { return a.role }

// generate resolves the org/agent provider, calls the LLM, and packages the
// result as a TaskResult with a trace (model, tokens) and a rough cost. A
// provider error becomes a failed task (surfaced to the UI) rather than an
// orchestrator error, so one bad key doesn't crash the worker.
func (a *BaseAgent) generate(ctx context.Context, task *domain.Task, userPrompt string) (*domain.TaskResult, error) {
	start := time.Now()
	if a.resolver == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no LLM resolver configured"}, nil
	}
	provider := a.resolver.For(ctx, task.OrgID, a.name)
	resp, err := provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: a.systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    a.maxTokens,
		Temperature:  a.temperature,
		JSONMode:     a.jsonMode,
	})
	dur := int(time.Since(start).Milliseconds())
	if err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: err.Error(), DurationMS: dur}, nil
	}
	out, _ := json.Marshal(map[string]interface{}{
		"result": resp.Content,
		"trace": map[string]interface{}{
			"model":        resp.ModelUsed,
			"total_tokens": resp.TotalTokens,
			"finish":       resp.FinishReason,
		},
	})
	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    out,
		DurationMS: dur,
		Cost:       float64(resp.TotalTokens) / 1000.0 * 0.002,
	}, nil
}

// promptFromTask renders the goal + any structured inputs into a user prompt.
func promptFromTask(task *domain.Task) string {
	p := "GOAL:\n" + task.Goal
	if len(task.Inputs) > 0 && string(task.Inputs) != "{}" && string(task.Inputs) != "null" {
		p += "\n\nINPUTS (JSON):\n" + string(task.Inputs)
	}
	return p
}
