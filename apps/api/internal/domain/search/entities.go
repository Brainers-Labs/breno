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
	// RRFScore is the reciprocal-rank fusion of this candidate's positions
	// across the arms (8C). It is 0 when the arms were combined by weights
	// instead — the two modes are config-switchable and only one runs.
	RRFScore float64 `json:"rrf_score,omitempty"`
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
	// Citations are the items this answer was grounded in, as a reopened
	// conversation needs them: what to open, and where. Built at read time
	// from RetrievedDocs (the ids that are actually persisted), not stored —
	// a title is not part of the answer, it is a view of it.
	Citations []DocCitation `json:"citations,omitempty"`
	// Context is the context packet (remembered facts with validity, changes,
	// decisions) the answer drew on — returned to clients as provenance, not
	// persisted with the history row.
	Context json.RawMessage `json:"context,omitempty"`
}

// DocCitation names one item an answer cited.
type DocCitation struct {
	DocumentID string `json:"document_id"`
	Title      string `json:"title,omitempty"`
	// URL is app-relative (/knowledge/<id>), like every other citation link.
	URL string `json:"url"`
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

// Filters narrow a search to a slice of the corpus. They are applied inside
// each retrieval arm's SQL, before its LIMIT — filtering afterwards would mean
// asking for the top 15 passages and then throwing most of them away, so a
// search for "PDFs from last week" would return whatever happened to survive a
// ranking it had no part in.
//
// Every field is a set of alternatives (OR within a field, AND across fields),
// and every empty field means "no opinion" rather than "match nothing".
type Filters struct {
	SpaceIDs        []string   `json:"space_ids,omitempty"`
	SourceProviders []string   `json:"source_providers,omitempty"`
	SourceTypes     []string   `json:"source_types,omitempty"`
	MimeTypes       []string   `json:"mime_types,omitempty"`
	Tags            []string   `json:"tags,omitempty"`
	OwnerIDs        []string   `json:"owner_ids,omitempty"`
	Visibility      []string   `json:"visibility,omitempty"`
	DateFrom        *time.Time `json:"date_from,omitempty"`
	DateTo          *time.Time `json:"date_to,omitempty"`
}

// IsZero reports whether the filter would exclude nothing.
func (f *Filters) IsZero() bool {
	if f == nil {
		return true
	}
	return len(f.SpaceIDs) == 0 && len(f.SourceProviders) == 0 && len(f.SourceTypes) == 0 &&
		len(f.MimeTypes) == 0 && len(f.Tags) == 0 && len(f.OwnerIDs) == 0 &&
		len(f.Visibility) == 0 && f.DateFrom == nil && f.DateTo == nil
}

type StructuredQuery struct {
	OriginalQuery string   `json:"original_query"`
	SearchMode    string   `json:"search_mode"` // EVIDENCE_ONLY, DOCUMENT_SEARCH, ENTITY_SEARCH, RELATIONSHIP_SEARCH, HYBRID, AUTO
	OrgID         string   `json:"org_id"`      // tenant scope — every retriever must filter by it
	UserID        string   `json:"user_id"`     // requesting identity — retrievers bind it to the ADR-010 space predicate; empty = commons/open spaces only
	RoleIDs       []string `json:"-"`           // requesting identity's RBAC roles — bound to the sensitivity-label grants (access.DocReadPredicate)
	// Filters is the typed, first-class narrowing (space, source, type, tag,
	// owner, date, visibility). Metadata is the loose escape hatch: exact
	// matches against evidence.metadata's keys, which is where a caller's own
	// capture fields live and where the query analyzer puts what it extracts.
	Filters       *Filters          `json:"filters,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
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
