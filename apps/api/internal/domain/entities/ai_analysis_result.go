package entities

import "time"

// AIAnalysisResult stores the aggregate summary of a completed AI processing job.
type AIAnalysisResult struct {
	ID                string    `json:"id"`
	DocID             string    `json:"doc_id"`
	JobID             string    `json:"job_id"`
	Summary           string    `json:"summary"`
	EntityCount       int       `json:"entity_count"`
	RelationshipCount int       `json:"relationship_count"`
	EvidenceCount     int       `json:"evidence_count"`
	ConfidenceScore   float64   `json:"confidence_score"`
	ModelProvider     string    `json:"model_provider"`
	PromptVersion     string    `json:"prompt_version"`
	TokensUsed        int       `json:"tokens_used"`
	ProcessingMs      int64     `json:"processing_ms"`
	RawOutput         string    `json:"raw_output"` // JSON string of raw model response
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
