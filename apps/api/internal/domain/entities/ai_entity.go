package entities

import "time"

// AIEntity represents a structured knowledge entity extracted by the AI pipeline.
// Every entity is traceable to a source document, a processing job, and a text chunk.
type AIEntity struct {
	ID              string    `json:"id"`
	DocID           string    `json:"doc_id"`
	JobID           string    `json:"job_id"`
	EntityType      string    `json:"entity_type"` // PERSON, ORG, PROJECT, POLICY, TECHNOLOGY...
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	ConfidenceScore float64   `json:"confidence_score"` // 0.0–1.0
	SourceText      string    `json:"source_text"`      // verbatim supporting quote
	ChunkID         string    `json:"chunk_id"`
	Metadata        string    `json:"metadata"`               // JSON string
	CanonicalID     string    `json:"canonical_id,omitempty"` // canonical_entities.id (035); empty = unresolved
	Sensitivity     string    `json:"sensitivity,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}
