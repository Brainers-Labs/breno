package search

import "context"

type EmbeddingProvider interface {
	GenerateEmbedding(ctx context.Context, text string) ([]float64, error)
	Name() string
	Version() string
	Dimensions() int
}

type SimilarityProvider interface {
	// userID scopes results to documents the requester may read (ADR-010);
	// empty means commons + open spaces only.
	ComputeSimilarity(ctx context.Context, queryVector []float64, orgID, userID string, limit int) ([]*RetrievalCandidate, error)
}

type ConversationMemory interface {
	GetContext(ctx context.Context, sessionID string) (string, error)
	AppendMessage(ctx context.Context, sessionID, role, content string) error
}

type SearchCache interface {
	Get(ctx context.Context, key string) (*SearchHistoryEntry, error)
	Set(ctx context.Context, key string, val *SearchHistoryEntry) error
}

type EmbeddingCache interface {
	Get(ctx context.Context, text string) ([]float64, error)
	Set(ctx context.Context, text string, vector []float64) error
}

type PromptCache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, prompt string) error
}
