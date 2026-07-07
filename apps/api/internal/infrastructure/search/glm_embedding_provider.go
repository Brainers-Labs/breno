package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type GLMEmbeddingProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewGLMEmbeddingProvider(apiKey, baseURL string) *GLMEmbeddingProvider {
	if baseURL == "" {
		baseURL = "https://open.bigmodel.cn/api/paas/v4"
	}
	return &GLMEmbeddingProvider{
		apiKey:  apiKey,
		baseURL: baseURL,
		client:  &http.Client{Timeout: 15 * time.Second},
	}
}

type embeddingRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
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
	if p.apiKey == "" {
		return nil, fmt.Errorf("GLM API Key is empty")
	}

	reqBody := embeddingRequest{
		Model: "embedding-2",
		Input: text,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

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

func (p *GLMEmbeddingProvider) Name() string    { return "embedding-2" }
func (p *GLMEmbeddingProvider) Version() string { return "v1.0" }
func (p *GLMEmbeddingProvider) Dimensions() int { return embeddingDimensions }
