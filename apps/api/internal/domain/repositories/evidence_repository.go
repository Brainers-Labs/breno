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
	// GetContentByDocument returns the oldest evidence row's extracted text
	// and block-editor JSON (nil if never edited as blocks) for a document.
	GetContentByDocument(ctx context.Context, docID string) (extractedText string, contentJSON *string, err error)
	// UpdateContent overwrites the oldest evidence row's extracted text and
	// block JSON for a document — the block editor's save path.
	UpdateContent(ctx context.Context, docID string, extractedText string, contentJSON string) error
}
