package gemini

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/ai/providers"
)

func TestGenerate_AsksForLowReasoningEffort(t *testing.T) {
	t.Setenv("GEMINI_REASONING_EFFORT", "")
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(okBody("ok"))
	}))
	defer server.Close()

	p := New(Config{APIKey: "k", BaseURL: server.URL})
	if _, err := p.Generate(context.Background(), providers.GenerateRequest{UserPrompt: "hi", MaxTokens: 512}); err != nil {
		t.Fatal(err)
	}
	if got["reasoning_effort"] != "low" {
		t.Errorf("request carried reasoning_effort=%v, want low", got["reasoning_effort"])
	}
}
