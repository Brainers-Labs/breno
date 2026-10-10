package dto

import "encoding/json"

// SearchFilters is the wire shape of a search filter, mirroring
// domain/search.Filters. It is a deliberate duplicate: this package is the wire
// contract that the OpenAPI spec and both SDKs are checked against, and it
// holds no domain types. http.filtersToDomain is the one place the two meet.
//
// Every field is a set of alternatives (OR within a field, AND across fields);
// an empty field means "no opinion", never "match nothing".
type SearchFilters struct {
	SpaceIDs        []string `json:"space_ids,omitempty"`
	SourceProviders []string `json:"source_providers,omitempty"`
	SourceTypes     []string `json:"source_types,omitempty"`
	MimeTypes       []string `json:"mime_types,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	OwnerIDs        []string `json:"owner_ids,omitempty"`
	Visibility      []string `json:"visibility,omitempty"`
	DateFrom        string   `json:"date_from,omitempty"`
	DateTo          string   `json:"date_to,omitempty"`
}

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
	// Filters narrows what this answer may be grounded in (a space, a source,
	// a date range). The answer can only cite what survived them.
	Filters *SearchFilters `json:"filters,omitempty"`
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
	ChunkID    string `json:"chunk_id"`
	DocumentID string `json:"document_id"`
	// Title and URL identify the item this passage came from. A passage alone
	// is not a citable result: a client showing "…release blocked…" with no
	// title cannot tell the reader what to open. URL is the app-relative link
	// to the item (/knowledge/<id>), so it needs no configuration to build.
	Title           string  `json:"title"`
	URL             string  `json:"url"`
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
	// Filters are applied inside each retrieval arm, before its top-K — not to
	// the results afterwards, which would return "the best passages overall,
	// minus the ones you asked for".
	Filters *SearchFilters `json:"filters,omitempty"`
}

type SearchFeedbackRequest struct {
	HistoryID  string `json:"history_id"`
	Rating     string `json:"rating"`               // thumbs_up | thumbs_down | correction
	Correction string `json:"correction,omitempty"` // the user's corrected fact, when rating = correction
}
