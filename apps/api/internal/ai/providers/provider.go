package providers

import "context"

// GenerateRequest is the provider-agnostic request envelope for LLM calls.
type GenerateRequest struct {
	SystemPrompt string
	UserPrompt   string
	MaxTokens    int
	Temperature  float64
	// JSONMode instructs the provider to return strict JSON where supported
	JSONMode bool
}

// GenerateResponse is the provider-agnostic response envelope from LLM calls.
type GenerateResponse struct {
	Content       string
	PromptTokens  int
	OutputTokens  int
	TotalTokens   int
	ModelUsed     string
	FinishReason  string
}

// ModelProvider abstracts any LLM backend.
// Adding a new provider (OpenAI, Anthropic, Gemini, local Ollama)
// requires only implementing this interface — no changes to business logic.
type ModelProvider interface {
	// Generate calls the LLM and returns a structured response.
	Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)

	// Health verifies the provider is reachable and the API key is valid.
	Health(ctx context.Context) error

	// Name returns the provider's human-readable identifier (e.g. "glm-4-flash").
	Name() string
}
