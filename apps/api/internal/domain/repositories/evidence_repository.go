package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
)

type EvidenceRepository interface {
	Create(ctx context.Context, evidence *entities.Evidence) error
	GetByID(ctx context.Context, id string) (*entities.Evidence, error)
	ListByDocument(ctx context.Context, docID string) ([]*entities.Evidence, error)
	Delete(ctx context.Context, id string) error
	// GetContentByDocument returns the newest evidence row's extracted text
	// and block-editor JSON (nil if never edited as blocks) for a document —
	// the row the processing pipeline indexes (ListByDocument[0]).
	GetContentByDocument(ctx context.Context, docID string) (extractedText string, contentJSON *string, err error)
	// UpdateContent overwrites the newest evidence row's extracted text and
	// block JSON for a document — the block editor's save path.
	UpdateContent(ctx context.Context, docID string, extractedText string, contentJSON string) error
	// WordCountsForDocs returns docID → word count for the given documents,
	// read from the extraction-time metadata JSON — batched the same way
	// SummariesForDocs is, so a card list asking per card would issue a
	// query per tile.
	WordCountsForDocs(ctx context.Context, docIDs []string) (map[string]int, error)
}
