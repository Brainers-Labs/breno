package entities

import "time"

// AIRelationship represents a typed directed relationship between two AIEntities.
// Every relationship is evidence-backed and traceable to its source chunk.
type AIRelationship struct {
	ID              string    `json:"id"`
	DocID           string    `json:"doc_id"`
	JobID           string    `json:"job_id"`
	FromEntityID    string    `json:"from_entity_id"`
	ToEntityID      string    `json:"to_entity_id"`
	RelationType    string    `json:"relation_type"`    // WORKS_ON, REPORTS_TO, OWNS, USES...
	ConfidenceScore float64   `json:"confidence_score"`
	SourceText      string    `json:"source_text"`
	ChunkID         string    `json:"chunk_id"`
	Metadata        string    `json:"metadata"`
	CreatedAt       time.Time `json:"created_at"`
}
