package graph

import "time"

type CharacterRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type Evidence struct {
	ID             string          `json:"id"`
	SourceType     string          `json:"source_type"` // e.g. "DOCUMENT"
	DocumentID     string          `json:"document_id"`
	ChunkID        string          `json:"chunk_id"`
	CharacterRange *CharacterRange `json:"character_range,omitempty"`
	SourceText     string          `json:"source_text"`
	Confidence     float64         `json:"confidence"`
	ExtractionRun  string          `json:"extraction_run"` // Job ID / Run ID
	PromptVersion  string          `json:"prompt_version"`
	ModelVersion   string          `json:"model_version"`
	CreatedAt      time.Time       `json:"created_at"`
}
