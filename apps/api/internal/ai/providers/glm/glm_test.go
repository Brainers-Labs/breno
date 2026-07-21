package glm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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
	if p.cfg.Timeout != defaultTimeout {
		t.Errorf("Timeout = %v, want the default", p.cfg.Timeout)
	}
}

func TestName_ReturnsTheConfiguredModel(t *testing.T) {
	p := New(Config{Model: "glm-4-plus"})
	if got := p.Name(); got != "glm-4-plus" {
		t.Errorf("Name() = %q, want %q", got, "glm-4-plus")
	}
}

func TestGenerate_SendsRealHeadersAndParsesContent(t *testing.T) {
	var gotAuth string
	var gotBody chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(chatResponse{
			Model: "glm-4-flash",
			Choices: []struct {
				Message      chatMessage `json:"message"`
				FinishReason string      `json:"finish_reason"`
			}{{Message: chatMessage{Content: "hi there"}, FinishReason: "stop"}},
		})
	}))
	defer server.Close()

	p := New(Config{APIKey: "test-key", BaseURL: server.URL})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{
		SystemPrompt: "sys", UserPrompt: "hi", MaxTokens: 50,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization header = %q, want Bearer test-key", gotAuth)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Errorf("expected a system+user message pair, got %+v", gotBody.Messages)
	}
	if resp.Content != "hi there" || resp.FinishReason != "stop" {
		t.Errorf("resp = %+v, want Content=hi there FinishReason=stop", resp)
	}
}

func TestGenerate_JSONModeSetsResponseFormat(t *testing.T) {
	var gotBody chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(chatResponse{Choices: []struct {
			Message      chatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		}{{Message: chatMessage{Content: "{}"}}}})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	_, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi", JSONMode: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotBody.ResponseFmt == nil || gotBody.ResponseFmt.Type != "json_object" {
		t.Errorf("expected response_format json_object to be set, got %+v", gotBody.ResponseFmt)
	}
}

func TestGenerate_EmptyChoicesIsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(chatResponse{Model: "glm-4-flash"})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	if _, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"}); err == nil {
		t.Error("expected an error when GLM returns zero choices")
	}
}

func TestGenerate_NonRetryable4xxFailsOnFirstAttempt(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	if _, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"}); err == nil {
		t.Fatal("expected an error for a 400 response")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("expected exactly 1 attempt for a non-retryable error, got %d", got)
	}
}

func TestGenerate_RetriesOnRateLimitThenSucceeds(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(chatResponse{Choices: []struct {
			Message      chatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		}{{Message: chatMessage{Content: "recovered"}}}})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	resp, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("expected the retry to eventually succeed, got: %v", err)
	}
	if resp.Content != "recovered" {
		t.Errorf("Content = %q, want the successful retry's content", resp.Content)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Errorf("expected exactly 2 attempts (1 failure + 1 success), got %d", got)
	}
}

func TestGenerate_ExhaustsRetriesAndReturnsAWrappedError(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	_, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi"})
	if err == nil {
		t.Fatal("expected an error once every retry is exhausted")
	}
	if got := atomic.LoadInt32(&calls); got != maxRetries+1 {
		t.Errorf("expected exactly %d attempts (1 initial + %d retries), got %d", maxRetries+1, maxRetries, got)
	}
}

func TestHealth_ProbesWithJSONModeAndNoRetries(t *testing.T) {
	var calls int32
	var gotBody chatRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(chatResponse{Choices: []struct {
			Message      chatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		}{{Message: chatMessage{Content: `{"status":"ok"}`}}}})
	}))
	defer server.Close()

	p := New(Config{APIKey: "key", BaseURL: server.URL})
	if err := p.Health(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotBody.ResponseFmt == nil || gotBody.ResponseFmt.Type != "json_object" {
		t.Error("expected the health probe to request JSON mode")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("expected Health to call doGenerate directly (no retry loop), got %d calls", got)
	}
}

func TestIsRetryable(t *testing.T) {
	if !isRetryable(&RetryableError{Message: "rate limited"}) {
		t.Error("expected a *RetryableError to be retryable")
	}
	if isRetryable(&providersGenericError{}) {
		t.Error("expected a plain error type to not be retryable")
	}
}

// providersGenericError is a minimal non-RetryableError for the isRetryable
// negative case above.
type providersGenericError struct{}

func (*providersGenericError) Error() string { return "generic" }
