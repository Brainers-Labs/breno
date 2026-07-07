package trust

import (
	"time"
)

type SourceAuthority struct {
	ID             string    `json:"id"`
	SourceType     string    `json:"source_type"`
	AuthorityScore float64   `json:"authority_score"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type TrustScore struct {
	ID                  string     `json:"id"`
	EntityID            string     `json:"entity_id"`
	EntityType          string     `json:"entity_type"`
	SemanticConfidence  float64    `json:"semantic_confidence"`
	RetrievalConfidence float64    `json:"retrieval_confidence"`
	GroundingScore      float64    `json:"grounding_score"`
	FreshnessScore      float64    `json:"freshness_score"`
	AuthorityScore      float64    `json:"authority_score"`
	ConsensusScore      float64    `json:"consensus_score"`
	ReasoningConfidence float64    `json:"reasoning_confidence"`
	OverallTrust        float64    `json:"overall_trust"`
	LastVerified        *time.Time `json:"last_verified,omitempty"`
	LastSeen            time.Time  `json:"last_seen"`
	LastModified        time.Time  `json:"last_modified"`
	VerificationDue     *time.Time `json:"verification_due,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type GroundingStatement struct {
	ID              string    `json:"id"`
	HistoryID       string    `json:"history_id"`
	Statement       string    `json:"statement"`
	GroundingStatus string    `json:"grounding_status"` // GROUNDED, PARTIAL, UNGROUNDED
	SourceChunkIDs  []string  `json:"source_chunk_ids"`
	AuditNotes      string    `json:"audit_notes"`
	CreatedAt       time.Time `json:"created_at"`
}

type GroundingAudit struct {
	HistoryID  string                `json:"history_id"`
	Statements []*GroundingStatement `json:"statements"`
	Score      float64               `json:"score"`
}

type SearchProvenance struct {
	ID           string    `json:"id"`
	HistoryID    string    `json:"history_id"`
	ChunkID      string    `json:"chunk_id"`
	DocumentID   string    `json:"document_id"`
	IsCited      bool      `json:"is_cited"`
	Attributions string    `json:"attributions"` // JSON string or JSONB
	CreatedAt    time.Time `json:"created_at"`
}

type EntityProvenance struct {
	ID           string    `json:"id"`
	EntityID     string    `json:"entity_id"`
	EntityType   string    `json:"entity_type"`
	UpstreamID   string    `json:"upstream_id"`
	UpstreamType string    `json:"upstream_type"`
	RelationType string    `json:"relation_type"` // CREATED_BY, SOURCE_EVENT, WORKFLOW, CONNECTOR, USER
	CreatedAt    time.Time `json:"created_at"`
}

type ReasoningTrace struct {
	ID               string    `json:"id"`
	HistoryID        string    `json:"history_id"`
	StepName         string    `json:"step_name"`
	StepDescription  string    `json:"step_description"`
	InputPayload     string    `json:"input_payload"`  // JSON representation
	OutputPayload    string    `json:"output_payload"` // JSON representation
	ConfidenceBounds float64   `json:"confidence_bounds"`
	CreatedAt        time.Time `json:"created_at"`
}

type KnowledgeConflict struct {
	ID              string     `json:"id"`
	EntityID        string     `json:"entity_id"`
	EntityType      string     `json:"entity_type"`
	PropertyName    string     `json:"property_name"`
	ValA            string     `json:"val_a"`
	SourceAID       string     `json:"source_a_id"`
	SourceAType     string     `json:"source_a_type"`
	ValB            string     `json:"val_b"`
	SourceBID       string     `json:"source_b_id"`
	SourceBType     string     `json:"source_b_type"`
	Status          string     `json:"status"` // pending_review, resolved
	ResolutionNotes string     `json:"resolution_notes,omitempty"`
	ResolvedBy      string     `json:"resolved_by,omitempty"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type TrustAlert struct {
	ID         string    `json:"id"`
	AlertType  string    `json:"alert_type"` // low_confidence, conflict, hallucination
	Severity   string    `json:"severity"`   // low, medium, high, critical
	Message    string    `json:"message"`
	EntityID   string    `json:"entity_id,omitempty"`
	EntityType string    `json:"entity_type,omitempty"`
	Metadata   string    `json:"metadata"` // JSON
	Resolved   bool      `json:"resolved"`
	CreatedAt  time.Time `json:"created_at"`
}

type HallucinationReport struct {
	ID              string    `json:"id"`
	HistoryID       string    `json:"history_id"`
	GroundingScore  float64   `json:"grounding_score"`
	RawAnswer       string    `json:"raw_answer"`
	CorrectedAnswer string    `json:"corrected_answer,omitempty"`
	DetectedAt      time.Time `json:"detected_at"`
}

type AIMetrics struct {
	ID                    string    `json:"id"`
	HistoryID             string    `json:"history_id"`
	Model                 string    `json:"model"`
	LatencyMS             int       `json:"latency_ms"`
	PromptTokens          int       `json:"prompt_tokens"`
	CompletionTokens      int       `json:"completion_tokens"`
	CacheHitRatio         float64   `json:"cache_hit_ratio"`
	RetrievalLatencyMS    int       `json:"retrieval_latency_ms"`
	GraphLatencyMS        int       `json:"graph_latency_ms"`
	ReasoningLatencyMS    int       `json:"reasoning_latency_ms"`
	WorkflowDurationMS    int       `json:"workflow_duration_ms"`
	ConnectorLatencyMS    int       `json:"connector_latency_ms"`
	MemoryRetrievalTimeMS int       `json:"memory_retrieval_time_ms"`
	HallucinationRate     float64   `json:"hallucination_rate"`
	RetryCount            int       `json:"retry_count"`
	FallbackCount         int       `json:"fallback_count"`
	CreatedAt             time.Time `json:"created_at"`
}

type EvidenceLink struct {
	ID         string    `json:"id"`
	EntityID   string    `json:"entity_id"`
	EntityType string    `json:"entity_type"`
	EvidenceID string    `json:"evidence_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type AuditEvent struct {
	ID        string    `json:"id"`
	EventType string    `json:"event_type"`
	Actor     string    `json:"actor"`
	Details   string    `json:"details"` // JSON
	CreatedAt time.Time `json:"created_at"`
}
