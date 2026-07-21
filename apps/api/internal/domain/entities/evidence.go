package entities

import "time"

type Evidence struct {
	ID              string     `json:"id"`
	DocID           string     `json:"doc_id"`
	ExtractedText   string     `json:"extracted_text"`
	ConfidenceScore float64    `json:"confidence_score"`
	Metadata        string     `json:"metadata"` // JSON string representation
	// ContentJSON is the block-editor's own document (an opaque JSON blob —
	// this layer never parses it), present once a note has been opened in
	// the block editor at least once; nil for everything else.
	ContentJSON *string    `json:"content_json,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}
