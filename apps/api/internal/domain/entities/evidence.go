package entities

import "time"

type Evidence struct {
	ID              string     `json:"id"`
	DocID           string     `json:"doc_id"`
	ExtractedText   string     `json:"extracted_text"`
	ConfidenceScore float64    `json:"confidence_score"`
	Metadata        string     `json:"metadata"` // JSON string representation
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}
