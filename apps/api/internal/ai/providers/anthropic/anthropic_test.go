package anthropic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/ai/providers"
)

func TestNew_AppliesDefaults(t *testing.T) {
	p := New(Config{APIKey: "key"})
	if p.cfg.BaseURL != defaultBaseURL {
		t.Errorf("BaseURL = %q, want the default", p.cfg.BaseURL)
	}
	if p.cfg.Model != defaultModel {
		t.Errorf("Model = %q, want the default", p.cfg.Model)
	}
}

func TestName_IncludesTheConfiguredModel(t *testing.T) {
	p := New(Config{APIKey: "key", Model: "claude-opus-4-8"})
	if got := p.Name(); got != "anthropic:claude-opus-4-8" {
		t.Errorf("Name() = %q, want it to include the configured model", got)
	}
}

func TestGenerate_SendsRealHeadersAndParsesTextContent(t *testing.T) {
	var gotAPIKey, gotVersion, gotContentType string
	var gotBody messagesRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(messagesResponse{
			Content: []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}{{Type: "text", Text: "hello there"}},
			Model:      "claude-sonnet-5",
			StopReason: "end_turn",
		})
	}))
	defer server.Close()

	p := New(Config{APIKey: "test-key", BaseURL: server.URL, Model: "claude-sonnet-5"})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{
		SystemPrompt: "be nice", UserPrompt: "hi", MaxTokens: 100, Temperature: 0.5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotAPIKey != "test-key" {
		t.Errorf("x-api-key header = %q, want the configured key", gotAPIKey)
	}
	if gotVersion != apiVersion {
		t.Errorf("anthropic-version header = %q, want %q", gotVersion, apiVersion)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type header = %q, want application/json", gotContentType)
	}
	if gotBody.System != "be nice" || gotBody.MaxTokens != 100 {
		t.Errorf("request body not passed through correctly: %+v", gotBody)
	}
	if resp.Content != "hello there" {
		t.Errorf("Content = %q, want the concatenated text blocks", resp.Content)
	}
	if resp.FinishReason != "end_turn" {
		t.Errorf("FinishReason = %q, want end_turn", resp.FinishReason)
	}
}

func TestGenerate_DefaultsMaxTokensWhenUnset(t *testing.T) {
	var gotBody messagesRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(messagesResponse{})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	_, _ = p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if gotBody.MaxTokens != 1024 {
		t.Errorf("MaxTokens = %d, want the default of 1024 when the caller doesn't set one", gotBody.MaxTokens)
	}
}

func TestGenerate_ConcatenatesOnlyTextContentBlocks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(messagesResponse{
			Content: []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}{
				{Type: "text", Text: "part one "},
				{Type: "tool_use", Text: "should be ignored"},
				{Type: "text", Text: "part two"},
			},
		})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "part one part two" {
		t.Errorf("Content = %q, want only the text blocks concatenated in order", resp.Content)
	}
}

func TestGenerate_NonOKStatusReturnsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	if _, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"}); err == nil {
		t.Error("expected a non-200 response to produce an error")
	}
}

func TestHealth_RejectsAMissingAPIKeyWithoutMakingARequest(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer server.Close()

	p := New(Config{APIKey: "", BaseURL: server.URL})
	if err := p.Health(context.Background()); err == nil {
		t.Error("expected Health to fail fast with no API key configured")
	}
	if called {
		t.Error("expected Health to reject a missing API key before ever calling the API")
	}
}

func TestHealth_SucceedsWhenGenerateSucceeds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(messagesResponse{Content: []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{{Type: "text", Text: "OK"}}})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	if err := p.Health(context.Background()); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
