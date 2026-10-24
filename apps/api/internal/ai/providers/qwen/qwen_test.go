package qwen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/ai/providers"
)

// TestGenerate_ParsesOpenAICompatResponse proves the provider speaks the
// DashScope OpenAI-compatible /chat/completions contract.
func TestGenerate_ParsesOpenAICompatResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing/wrong auth header: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"qwen-plus","choices":[{"message":{"role":"assistant","content":"hello world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`))
	}))
	defer srv.Close()

	p := New(Config{APIKey: "test-key", BaseURL: srv.URL, Model: "qwen-plus"})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.Content != "hello world" || resp.TotalTokens != 7 || resp.ModelUsed != "qwen-plus" {
		t.Errorf("bad response: %+v", resp)
	}
	if p.Name() != "qwen-plus" {
		t.Errorf("Name() = %q", p.Name())
	}
}

// TestGenerateStream_ParsesSSE proves streaming assembles delta chunks in
// order and delivers a terminal chunk with the full text.
func TestGenerateStream_ParsesSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, frame := range []string{
			`data: {"model":"qwen-plus","choices":[{"delta":{"content":"The "}}]}`,
			`data: {"choices":[{"delta":{"content":"answer."},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`,
			`data: [DONE]`,
		} {
			_, _ = w.Write([]byte(frame + "\n\n"))
		}
	}))
	defer srv.Close()

	p := New(Config{APIKey: "k", BaseURL: srv.URL, Model: "qwen-plus"})
	ch, err := p.GenerateStream(context.Background(), providers.GenerateRequest{UserPrompt: "q"})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	var got strings.Builder
	var final providers.GenerateResponse
	done := 0
	for c := range ch {
		if c.Done {
			done++
			final = c.Response
			if c.Err != nil {
				t.Fatalf("terminal err: %v", c.Err)
			}
			continue
		}
		got.WriteString(c.Text)
	}
	if done != 1 {
		t.Fatalf("terminal chunks = %d, want 1", done)
	}
	if got.String() != "The answer." || final.Content != "The answer." || final.TotalTokens != 5 {
		t.Errorf("streamed %q / final %+v", got.String(), final)
	}
}

// TestHealth_RejectsMissingKey keeps the no-key path from hitting the network.
func TestHealth_RejectsMissingKey(t *testing.T) {
	if err := New(Config{}).Health(context.Background()); err == nil {
		t.Error("expected error when API key is empty")
	}
}

// Gemini's hidden thinking counts against max_tokens, so over the Gemini endpoint the
// request asks for low reasoning effort; other providers never receive the field.
func TestBuildBody_ReasoningEffortOnlyForGemini(t *testing.T) {
	t.Setenv("GEMINI_REASONING_EFFORT", "")
	g := New(Config{APIKey: "k", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Model: "gemini-flash-latest"})
	if got := g.buildBody(providers.GenerateRequest{UserPrompt: "x", MaxTokens: 512}, false).ReasoningEffort; got != "low" {
		t.Errorf("gemini reasoning effort = %q, want low", got)
	}
	d := New(Config{APIKey: "k", BaseURL: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"})
	if got := d.buildBody(providers.GenerateRequest{UserPrompt: "x"}, true).ReasoningEffort; got != "" {
		t.Errorf("dashscope reasoning effort = %q, want none", got)
	}
}
