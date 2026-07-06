package dto

// AnalysisResponse is returned by GET /api/v1/documents/{id}/analysis
type AnalysisResponse struct {
	DocumentID        string            `json:"document_id"`
	JobID             string            `json:"job_id"`
	Status            string            `json:"status"`
	Summary           string            `json:"summary"`
	Entities          []EntityDTO       `json:"entities"`
	Relationships     []RelationshipDTO `json:"relationships"`
	EntityCount       int               `json:"entity_count"`
	RelationshipCount int               `json:"relationship_count"`
	EvidenceCount     int               `json:"evidence_count"`
	ConfidenceScore   float64           `json:"confidence_score"`
	ModelProvider     string            `json:"model_provider"`
	PromptVersion     string            `json:"prompt_version"`
	TokensUsed        int               `json:"tokens_used"`
	ProcessingMs      int64             `json:"processing_ms"`
}

// EntityDTO is the public representation of an extracted entity.
type EntityDTO struct {
	ID              string  `json:"id"`
	EntityType      string  `json:"entity_type"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	ConfidenceScore float64 `json:"confidence_score"`
	SourceText      string  `json:"source_text"`
	ChunkID         string  `json:"chunk_id"`
}

// RelationshipDTO is the public representation of an extracted relationship.
type RelationshipDTO struct {
	ID              string  `json:"id"`
	RelationType    string  `json:"relation_type"`
	FromEntityID    string  `json:"from_entity_id"`
	ToEntityID      string  `json:"to_entity_id"`
	ConfidenceScore float64 `json:"confidence_score"`
	SourceText      string  `json:"source_text"`
	ChunkID         string  `json:"chunk_id"`
}

// TriggerProcessingResponse is returned by POST /api/v1/processing/run/{documentId}
type TriggerProcessingResponse struct {
	JobID      string `json:"job_id"`
	DocumentID string `json:"document_id"`
	Status     string `json:"status"`
	Message    string `json:"message"`
}

// ProcessingStatusResponse is returned by GET /api/v1/processing/status/{jobId}
type ProcessingStatusResponse struct {
	JobID      string `json:"job_id"`
	DocumentID string `json:"document_id"`
	Status     string `json:"status"`
	LastError  string `json:"last_error,omitempty"`
}
