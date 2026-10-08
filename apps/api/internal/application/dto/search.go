package dto

import "encoding/json"

type SearchAskRequest struct {
	Question string `json:"question"`
	Mode     string `json:"mode,omitempty"`
	// Sources selects the retrieval legs: "" / "knowledge" (default) is
	// document-grounded only; "web" is live web search only; "both" combines
	// them. Unrecognized values fall back to "knowledge".
	Sources string `json:"sources,omitempty"`
	// DocumentID scopes retrieval to one saved item — the personal edition's
	// per-card chat tab. Empty means org-wide, the existing behavior.
	DocumentID string `json:"document_id,omitempty"`
	// ConversationID groups this turn with prior ones into one thread for the
	// chat-history sidebar. The frontend mints a fresh one per "New chat" and
	// resends it on every subsequent turn; empty means this ask doesn't belong
	// to any thread (won't appear in the sidebar, same as an MCP-originated ask).
	ConversationID string `json:"conversation_id,omitempty"`
}

type SearchAnswerData struct {
	Answer           string          `json:"answer"`
	Confidence       float64         `json:"confidence"`
	SearchMode       string          `json:"search_mode"`
	PromptVersion    string          `json:"prompt_version"`
	ModelVersion     string          `json:"model_version"`
	RetrievalVersion string          `json:"retrieval_version"`
	ProcessingTimeMs int             `json:"processing_time_ms"`
	Evidence         []*CandidateDTO `json:"evidence"`
	HistoryID        string          `json:"history_id"`
	Suggestions      []string        `json:"suggestions"`
	// InsufficientEvidence is true only when the deterministic evidence-first
	// refusal fired on a "my brain" (knowledge-only) ask — the frontend uses
	// this, not string-matching the answer, to offer a one-click "search the
	// web instead?" follow-up.
	InsufficientEvidence bool `json:"insufficient_evidence,omitempty"`
	// Context is what the workspace remembered that the answer used: facts
	// (with validity), changes and decisions — the answer's visible provenance.
	Context json.RawMessage `json:"context,omitempty"`
}

type CandidateDTO struct {
	ChunkID         string  `json:"chunk_id"`
	DocumentID      string  `json:"document_id"`
	Text            string  `json:"text"`
	Method          string  `json:"method"`
	SemanticScore   float64 `json:"semantic_score"`
	KeywordScore    float64 `json:"keyword_score"`
	GraphScore      float64 `json:"graph_score"`
	FreshnessScore  float64 `json:"freshness_score"`
	ConfidenceScore float64 `json:"confidence_score"`
	FinalScore      float64 `json:"final_score"`
	// Source is where the cited item came from (synced items only).
	Source *SourceRef `json:"source,omitempty"`
}

type SearchQueryRequest struct {
	Query string `json:"query"`
	Mode  string `json:"mode,omitempty"`
}

type SearchFeedbackRequest struct {
	HistoryID  string `json:"history_id"`
	Rating     string `json:"rating"`               // thumbs_up | thumbs_down | correction
	Correction string `json:"correction,omitempty"` // the user's corrected fact, when rating = correction
}
