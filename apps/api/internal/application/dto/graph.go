package dto

import "time"

type GraphNodeDTO struct {
	ID                string    `json:"id"`
	OrgID             string    `json:"org_id"`
	Type              string    `json:"type"`
	Name              string    `json:"name"`
	CanonicalName     string    `json:"canonical_name"`
	Description       string    `json:"description"`
	Confidence        float64   `json:"confidence"`
	DocCount          int       `json:"doc_count"`
	EvidenceCount     int       `json:"evidence_count"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	ProcessingVersion string    `json:"processing_version"`
}

type GraphEdgeDTO struct {
	ID                 string    `json:"id"`
	Type               string    `json:"type"`
	Confidence         float64   `json:"confidence"`
	SourceNodeID       string    `json:"source_node_id"`
	TargetNodeID       string    `json:"target_node_id"`
	SupportingEvidence []string  `json:"supporting_evidence"`
	DocIDs             []string  `json:"doc_ids"`
	DocCount           int       `json:"doc_count"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type GraphResponse struct {
	Nodes []*GraphNodeDTO `json:"nodes"`
	Edges []*GraphEdgeDTO `json:"edges"`
}

type GraphSearchRequest struct {
	Query  string   `json:"query"`
	Types  []string `json:"types"`
	Limit  int      `json:"limit"`
	Offset int      `json:"offset"`
}

type GraphSearchResponse struct {
	Nodes []*GraphNodeDTO `json:"nodes"`
}

type GraphStatisticsDTO struct {
	TotalEntities           int64   `json:"total_entities"`
	TotalRelationships      int64   `json:"total_relationships"`
	AverageNodeDegree       float64 `json:"average_node_degree"`
	ConnectedComponents     int64   `json:"connected_components"`
	IsolatedNodes           int64   `json:"isolated_nodes"`
	GraphDensity            float64 `json:"graph_density"`
	LargestEntityType       string  `json:"largest_entity_type"`
	LargestRelationshipType string  `json:"largest_relationship_type"`
	AverageEvidencePerNode  float64 `json:"average_evidence_per_node"`
	ProcessingSuccessRate   float64 `json:"processing_success_rate"`
	DocumentsProcessed      int64   `json:"documents_processed"`
}

type CharacterRangeDTO struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type EvidenceDTO struct {
	ID             string             `json:"id"`
	SourceType     string             `json:"source_type"`
	DocumentID     string             `json:"document_id"`
	ChunkID        string             `json:"chunk_id"`
	CharacterRange *CharacterRangeDTO `json:"character_range,omitempty"`
	SourceText     string             `json:"source_text"`
	Confidence     float64            `json:"confidence"`
	ExtractionRun  string             `json:"extraction_run"`
	PromptVersion  string             `json:"prompt_version"`
	ModelVersion   string             `json:"model_version"`
	CreatedAt      time.Time          `json:"created_at"`
}
