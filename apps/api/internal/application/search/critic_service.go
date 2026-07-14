package search

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"company-brain/api/internal/ai/providers"
)

// CriticFlag gates the verifier loop per org (latency cost: one extra fast
// LLM call per answer, plus one regeneration when verification fails).
const CriticFlag = "critic_loop"

// CriticVerdict is the verifier's judgment of a draft answer.
type CriticVerdict struct {
	Pass     bool   `json:"pass"`
	Critique string `json:"critique"`
}

// CriticService implements the Verifier half of the Planner→Executor→Critic
// loop (P4.1): a second model pass checks the draft answer against the exact
// context the generator saw, BEFORE the answer is delivered. A failed
// verdict triggers one guided regeneration with the critique injected. This
// is pre-delivery correction; the post-hoc grounding audit (trust layer)
// remains unchanged and independent.
type CriticService struct {
	provider providers.ModelProvider
	flags    FlagChecker
	log      *slog.Logger
}

func NewCriticService(provider providers.ModelProvider, flags FlagChecker, log *slog.Logger) *CriticService {
	return &CriticService{provider: provider, flags: flags, log: log}
}

// Enabled reports whether the org has the critic loop turned on.
func (c *CriticService) Enabled(ctx context.Context, orgID string) bool {
	return c != nil && c.flags != nil && c.flags.IsEnabled(ctx, orgID, CriticFlag)
}

const criticSystemPrompt = `You are a strict answer verifier for an evidence-grounded assistant.
You receive the CONTEXT an assistant was given and the DRAFT ANSWER it produced.
Check ONLY these failure modes:
1. Claims in the draft not supported by the context (invented facts, numbers, names).
2. Contradictions of the context.
3. Ignoring an authoritative USER CORRECTION present in the context.
Citations, phrasing, and omissions are NOT failures. Refusals ("insufficient information") always pass.
Respond with ONLY a JSON object: {"pass": true|false, "critique": "<empty when pass; otherwise 1-3 short sentences naming each unsupported or contradicted claim>"}`

// Verify judges a draft answer against its context. Errors degrade to a
// passing verdict — the critic must never break the answer path.
func (c *CriticService) Verify(ctx context.Context, question, contextText, draft string) CriticVerdict {
	resp, err := c.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: criticSystemPrompt,
		UserPrompt: fmt.Sprintf("QUESTION:\n%s\n\nCONTEXT:\n%s\n\nDRAFT ANSWER:\n%s",
			question, contextText, draft),
		MaxTokens:   250,
		Temperature: 0.0,
		JSONMode:    true,
	})
	if err != nil {
		c.log.Warn("critic verification degraded — passing by default", "error", err)
		return CriticVerdict{Pass: true}
	}

	raw := strings.TrimSpace(resp.Content)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")

	var v CriticVerdict
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &v); err != nil {
		c.log.Warn("critic returned unparseable verdict — passing by default", "raw", raw[:min(len(raw), 120)])
		return CriticVerdict{Pass: true}
	}
	return v
}

// RegenerationPrompt builds the guided second attempt: the original task plus
// the critic's findings as hard constraints.
func (c *CriticService) RegenerationPrompt(question, contextText, critique string) string {
	return fmt.Sprintf(`Answer the question using ONLY the provided context.

A verifier reviewed your previous draft and found these problems — you MUST fix them:
%s

Remove or correct every unsupported claim. If the context cannot support an answer, say so plainly.

CONTEXT:
%s

QUESTION: %s`, critique, contextText, question)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
