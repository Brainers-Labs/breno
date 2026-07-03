package graph

import "time"

type Relationship struct {
	ID                 string           `json:"id"`
	Type               string           `json:"type"`
	Confidence         float64          `json:"confidence"`
	FromEntityID       string           `json:"from_entity_id"`
	ToEntityID         string           `json:"to_entity_id"`
	SupportingEvidence []string         `json:"supporting_evidence"` // Postgres raw relationship IDs
	DocIDs             []string         `json:"doc_ids"`             // Document IDs supporting this relationship
	DocCount           int              `json:"doc_count"`
	Status             ProjectionStatus `json:"status"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}
