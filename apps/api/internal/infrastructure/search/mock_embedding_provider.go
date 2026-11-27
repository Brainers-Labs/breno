package search

import (
	"context"
	"crypto/sha256"
	"math/rand"
)

type MockEmbeddingProvider struct{}

func NewMockEmbeddingProvider() *MockEmbeddingProvider {
	return &MockEmbeddingProvider{}
}

func (m *MockEmbeddingProvider) GenerateEmbedding(ctx context.Context, text string) ([]float64, error) {
	h := sha256.Sum256([]byte(text))
	var seed int64
	for i := 0; i < 8; i++ {
		seed = (seed << 8) | int64(h[i])
	}
	r := rand.New(rand.NewSource(seed)) // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision

	vec := make([]float64, embeddingDimensions)
	for i := 0; i < embeddingDimensions; i++ {
		vec[i] = r.Float64()*2.0 - 1.0
	}
	return vec, nil
}

func (m *MockEmbeddingProvider) Name() string    { return "mock-embedding-model" }
func (m *MockEmbeddingProvider) Version() string { return "v1.0" }
func (m *MockEmbeddingProvider) Dimensions() int { return embeddingDimensions }
