package search

import "context"

type EmbeddingProvider interface {
	GenerateEmbedding(ctx context.Context, text string) ([]float64, error)
	Name() string
	Version() string
	Dimensions() int
}

type SimilarityProvider interface {
	// userID + roleIDs scope results to documents the requester may read
	// (access.DocReadPredicate: spaces AND sensitivity labels); empty means
	// commons + open spaces, public/internal only.
	//
	// filters narrow the candidate set inside the query, before the LIMIT: a
	// search that asks for one space must get the best passages *in that
	// space*, not the best passages overall that happen to be in it.
	ComputeSimilarity(ctx context.Context, queryVector []float64, orgID, userID string, roleIDs []string, filters *Filters, limit int) ([]*RetrievalCandidate, error)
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
