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
	Content      string
	PromptTokens int
	OutputTokens int
	TotalTokens  int
	ModelUsed    string
	FinishReason string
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

// StreamChunk is one increment of a streamed generation. Text chunks arrive
// in order; exactly one terminal chunk follows with Done=true, carrying
// either the full assembled response (Response) or a mid-stream failure
// (Err).
type StreamChunk struct {
	Text     string
	Done     bool
	Err      error
	Response GenerateResponse
}

// StreamingProvider is implemented by providers whose APIs deliver tokens
// incrementally. Producers close the channel after the terminal chunk and
// respect ctx cancellation; callers must drain the channel.
type StreamingProvider interface {
	GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamChunk, error)
}

// GenerateStreamOrFallback streams when the provider supports it, and
// otherwise degrades to a blocking Generate delivered as a single chunk —
// callers get one code path regardless of backend capability.
func GenerateStreamOrFallback(ctx context.Context, p ModelProvider, req GenerateRequest) (<-chan StreamChunk, error) {
	if sp, ok := p.(StreamingProvider); ok {
		return sp.GenerateStream(ctx, req)
	}
	ch := make(chan StreamChunk, 2)
	go func() {
		defer close(ch)
		resp, err := p.Generate(ctx, req)
		if err != nil {
			ch <- StreamChunk{Done: true, Err: err}
			return
		}
		ch <- StreamChunk{Text: resp.Content}
		ch <- StreamChunk{Done: true, Response: resp}
	}()
	return ch, nil
}
