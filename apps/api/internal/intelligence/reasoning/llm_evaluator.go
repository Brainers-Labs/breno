package reasoning

import (
	"context"
	"encoding/json"
	"strings"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
)

// LLMStrategyEvaluator generates decision alternatives with a real model,
// falling back to the deterministic heuristic evaluator when the model is
// unavailable or returns unparseable output (audit AI-5: reasoning had a
// deliberative structure but no deliberator). Decision rationales produced
// this way are model-attributed.
type LLMStrategyEvaluator struct {
	provider providers.ModelProvider
	fallback StrategyEvaluator
}

func NewLLMStrategyEvaluator(provider providers.ModelProvider) *LLMStrategyEvaluator {
	return &LLMStrategyEvaluator{
		provider: provider,
		fallback: &DefaultStrategyEvaluator{},
	}
}

const evaluatorSystemPrompt = `You are a strategic reasoning engine. Given a problem and goal, produce 2-4 distinct decision alternatives. For each, score these 0.0-1.0: score (overall quality), risk, cost, time, confidence, alignment (to the goal). Provide a concise rationale.
Respond ONLY with a raw JSON array:
[{"strategy":"name","score":0.8,"risk":0.2,"cost":0.3,"time":0.4,"confidence":0.85,"alignment":0.9,"rationale":"why"}]`

func (e *LLMStrategyEvaluator) Evaluate(ctx context.Context, problem string, goal *domain.Goal) ([]Alternative, error) {
	if e.provider == nil {
		return e.fallback.Evaluate(ctx, problem, goal)
	}

	goalDesc := ""
	if goal != nil {
		goalDesc = goal.Title
	}
	resp, err := e.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: evaluatorSystemPrompt,
		UserPrompt:   "Problem: " + problem + "\nGoal: " + goalDesc,
		Temperature:  0.2,
		MaxTokens:    1024,
		JSONMode:     true,
	})
	if err != nil {
		return e.fallback.Evaluate(ctx, problem, goal)
	}

	content := resp.Content
	if i := strings.Index(content, "["); i != -1 {
		if j := strings.LastIndex(content, "]"); j > i {
			content = content[i : j+1]
		}
	}
	var alts []Alternative
	if jsonErr := json.Unmarshal([]byte(content), &alts); jsonErr != nil || len(alts) == 0 {
		return e.fallback.Evaluate(ctx, problem, goal)
	}
	// Attribute the rationale to the model so decision records show it.
	for i := range alts {
		if alts[i].Rationale != "" {
			alts[i].Rationale = "[" + resp.ModelUsed + "] " + alts[i].Rationale
		}
	}
	return alts, nil
}
