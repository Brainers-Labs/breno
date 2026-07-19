package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type GLMEmbeddingProvider struct {
	mu      sync.RWMutex
	apiKey  string
	baseURL string
	model   string
	client  *http.Client
}

// SetCredentials swaps the embedding API key (and optional base URL) at runtime
// so the Settings AI panel can enable real retrieval without a restart. Empty
// fields are left unchanged.
func (p *GLMEmbeddingProvider) SetCredentials(apiKey, baseURL string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if apiKey != "" {
		p.apiKey = apiKey
	}
	if baseURL != "" {
		p.baseURL = baseURL
	}
}

func (p *GLMEmbeddingProvider) key() string  { p.mu.RLock(); defer p.mu.RUnlock(); return p.apiKey }
func (p *GLMEmbeddingProvider) base() string { p.mu.RLock(); defer p.mu.RUnlock(); return p.baseURL }

func NewGLMEmbeddingProvider(apiKey, baseURL string) *GLMEmbeddingProvider {
	if baseURL == "" {
		baseURL = "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"
	}
	// The request/response shapes are OpenAI-compatible, so this provider
	// works against any compatible /embeddings endpoint; only the model
	// name differs per vendor, so the default has to follow the endpoint.
	// Sending Qwen's text-embedding-v3 to Gemini's compat layer 404s and
	// silently degrades every ask to lexical/graph retrieval (observed
	// live). EMBEDDING_MODEL_NAME (or legacy QWEN_EMBEDDING_MODEL)
	// overrides.
	model := os.Getenv("EMBEDDING_MODEL_NAME")
	if model == "" {
		model = os.Getenv("QWEN_EMBEDDING_MODEL")
	}
	if model == "" {
		if strings.Contains(baseURL, "generativelanguage.googleapis.com") {
			model = "gemini-embedding-001"
		} else {
			model = "text-embedding-v3"
		}
	}
	return &GLMEmbeddingProvider{
		apiKey:  apiKey,
		baseURL: baseURL,
		model:   model,
		client:  &http.Client{Timeout: 30 * time.Second},
	}
}

type embeddingRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
	// Dimensions pins the output width to the vector(1024) schema for models
	// whose native width differs (gemini-embedding-001 is 3072 by default).
	// Omitted for models that are natively 1024 so the previously-working
	// DashScope path sends exactly the request it always has.
	Dimensions int `json:"dimensions,omitempty"`
}

type embeddingResponse struct {
	Model string `json:"model"`
	Data  []struct {
		Index     int       `json:"index"`
		Object    string    `json:"object"`
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

func (p *GLMEmbeddingProvider) GenerateEmbedding(ctx context.Context, text string) ([]float64, error) {
	if p.key() == "" {
		return nil, fmt.Errorf("GLM API Key is empty")
	}

	reqBody := embeddingRequest{
		Model: p.model,
		Input: text,
	}
	if p.model == "gemini-embedding-001" {
		reqBody.Dimensions = embeddingDimensions
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base()+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.key())

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var res embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}

	if len(res.Data) == 0 {
		return nil, fmt.Errorf("API response returned empty embedding list")
	}

	return res.Data[0].Embedding, nil
}

func (p *GLMEmbeddingProvider) Name() string    { return p.model }
func (p *GLMEmbeddingProvider) Version() string { return "v1.0" }
func (p *GLMEmbeddingProvider) Dimensions() int { return embeddingDimensions }
