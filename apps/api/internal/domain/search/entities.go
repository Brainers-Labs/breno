package search

import (
	"encoding/json"
	"time"
)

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
	ID    string `json:"id"`
	OrgID string `json:"org_id"`
	// UserID and ConversationID are both nullable (empty string when unset) —
	// added in 062 alongside org_id (018), which itself started nullable.
	// UserID scopes the chat-history sidebar to its own author rather than
	// leaking every member's questions across a multi-user org; ConversationID
	// groups a back-and-forth into one thread instead of a flat per-question
	// log.
	UserID               string    `json:"user_id,omitempty"`
	ConversationID       string    `json:"conversation_id,omitempty"`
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
	// Context is the context packet (remembered facts with validity, changes,
	// decisions) the answer drew on — returned to clients as provenance, not
	// persisted with the history row.
	Context json.RawMessage `json:"context,omitempty"`
}

// Conversation is one thread's summary for a chat-history sidebar — derived
// from search_history's own rows (grouped by conversation_id) rather than a
// separate table, since every field it needs (a title, how many turns, when
// it was last active) already lives there.
type Conversation struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	MessageCount int       `json:"message_count"`
	LastActivity time.Time `json:"last_activity"`
}

type StructuredQuery struct {
	OriginalQuery string            `json:"original_query"`
	SearchMode    string            `json:"search_mode"` // EVIDENCE_ONLY, DOCUMENT_SEARCH, ENTITY_SEARCH, RELATIONSHIP_SEARCH, HYBRID, AUTO
	OrgID         string            `json:"org_id"`      // tenant scope — every retriever must filter by it
	UserID        string            `json:"user_id"`     // requesting identity — retrievers bind it to the ADR-010 space predicate; empty = commons/open spaces only
	RoleIDs       []string          `json:"-"`           // requesting identity's RBAC roles — bound to the sensitivity-label grants (access.DocReadPredicate)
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
