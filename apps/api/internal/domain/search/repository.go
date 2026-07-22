package search

import "context"

type SearchRepository interface {
	SaveEmbedding(ctx context.Context, evidenceID string, embedding []float64, modelName, modelVersion string, dims int, runID string, docVer int) error
	SaveChunkEmbedding(ctx context.Context, evidenceID string, chunkIndex int, chunkText string, embedding []float64, modelName string) error
	GetEmbedding(ctx context.Context, evidenceID string) ([]float64, error)
	SaveHistory(ctx context.Context, entry *SearchHistoryEntry) error
	GetHistory(ctx context.Context, orgID string, limit int) ([]*SearchHistoryEntry, error)
	UpdateFeedback(ctx context.Context, orgID string, historyID string, feedback string) error
	// ListConversations returns the user's own chat threads (org+user scoped),
	// most recently active first — the chat-history sidebar's list.
	ListConversations(ctx context.Context, orgID, userID string, limit int) ([]*Conversation, error)
	// GetConversation returns one thread's full turn-by-turn history, oldest
	// first, so the assistant page can hydrate a past conversation exactly as
	// it was asked.
	GetConversation(ctx context.Context, orgID, userID, conversationID string) ([]*SearchHistoryEntry, error)
}
