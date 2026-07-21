package search

import "time"

type RetrievalCandidate struct {
	ChunkID         string  `json:"chunk_id"`
	DocumentID      string  `json:"document_id"`
	Text            string  `json:"text"`
	Method          string  `json:"method"` // KEYWORD, SEMANTIC, GRAPH, HYBRID
	SemanticScore   float64 `json:"semantic_score"`
	KeywordScore    float64 `json:"keyword_score"`
	GraphScore      float64 `json:"graph_score"`
	FreshnessScore  float64 `json:"freshness_score"`
	ConfidenceScore float64 `json:"confidence_score"`
	FinalScore      float64 `json:"final_score"`
}

type SearchHistoryEntry struct {
	ID                   string    `json:"id"`
	OrgID                string    `json:"org_id"`
	Question             string    `json:"question"`
	Answer               string    `json:"answer"`
	Confidence           float64   `json:"confidence"`
	SearchMode           string    `json:"search_mode"`
	PromptVersion        string    `json:"prompt_version"`
	ModelVersion         string    `json:"model_version"`
	RetrievalVersion     string    `json:"retrieval_version"`
	ProcessingTimeMs     int       `json:"processing_time_ms"`
	RetrievedChunkCount  int       `json:"retrieved_chunk_count"`
	RetrievedEntityCount int       `json:"retrieved_entity_count"`
	RetrievedDocs        []string  `json:"retrieved_docs"`
	RetrievedEntities    []string  `json:"retrieved_entities"`
	Feedback             string    `json:"feedback"`
	TokensUsed           int       `json:"tokens_used"`
	CreatedAt            time.Time `json:"created_at"`
	// InsufficientEvidence is true only for the deterministic evidence-first
	// refusal (organizational-knowledge questions with too little/no
	// grounding) — set exactly where that refusal happens, never inferred
	// from the answer text, so the frontend can reliably offer a one-click
	// "search the web instead?" follow-up without string-matching.
	InsufficientEvidence bool `json:"insufficient_evidence,omitempty"`
}

type StructuredQuery struct {
	OriginalQuery string            `json:"original_query"`
	SearchMode    string            `json:"search_mode"` // EVIDENCE_ONLY, DOCUMENT_SEARCH, ENTITY_SEARCH, RELATIONSHIP_SEARCH, HYBRID, AUTO
	OrgID         string            `json:"org_id"`      // tenant scope — every retriever must filter by it
	UserID        string            `json:"user_id"`     // requesting identity — retrievers bind it to the ADR-010 space predicate; empty = commons/open spaces only
	Filters       map[string]string `json:"filters"`
	Entities      []string          `json:"entities"`
	TimeReference string            `json:"time_reference"`
	Limit         int               `json:"limit"`
}

type EvidenceChunk struct {
	ChunkID        string  `json:"chunk_id"`
	DocumentID     string  `json:"document_id"`
	Page           int     `json:"page"`
	Paragraph      int     `json:"paragraph"`
	Section        string  `json:"section"`
	Heading        string  `json:"heading"`
	CharStart      int     `json:"char_start"`
	CharEnd        int     `json:"char_end"`
	TokenCount     int     `json:"token_count"`
	DocumentType   string  `json:"document_type"` // e.g. EVIDENCE, POLICY, PROCESS, MEETING, OTHER
	ConfidenceType float64 `json:"confidence_type"`
}
