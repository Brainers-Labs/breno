package openai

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
	p := New(Config{APIKey: "key", Model: "gpt-4o-mini"})
	if got := p.Name(); got != "openai:gpt-4o-mini" {
		t.Errorf("Name() = %q, want it to include the configured model", got)
	}
}

func TestGenerate_SendsAuthAndParsesChoice(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody chatRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(chatResponse{
			Model: "gpt-4o",
			Choices: []struct {
				Message      chatMessage `json:"message"`
				FinishReason string      `json:"finish_reason"`
			}{{Message: chatMessage{Role: "assistant", Content: "hello there"}, FinishReason: "stop"}},
		})
	}))
	defer server.Close()

	p := New(Config{APIKey: "test-key", BaseURL: server.URL, Model: "gpt-4o"})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{
		SystemPrompt: "be nice", UserPrompt: "hi", MaxTokens: 100, Temperature: 0.5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q, want Bearer test-key", gotAuth)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Errorf("Messages = %+v, want a system then user message", gotBody.Messages)
	}
	if resp.Content != "hello there" {
		t.Errorf("Content = %q, want %q", resp.Content, "hello there")
	}
	if resp.FinishReason != "stop" {
		t.Errorf("FinishReason = %q, want %q", resp.FinishReason, "stop")
	}
}

func TestGenerate_NonOKStatusIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer server.Close()

	p := New(Config{APIKey: "bad-key", BaseURL: server.URL})
	_, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected an error for a non-200 response")
	}
}

func TestHealth_FailsWithoutAPIKey(t *testing.T) {
	p := New(Config{})
	if err := p.Health(context.Background()); err == nil {
		t.Error("expected Health to fail with no API key configured")
	}
}
