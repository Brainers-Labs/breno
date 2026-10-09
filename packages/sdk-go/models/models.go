// Package models holds the Breno public API's types. Field names match the
// OpenAPI schemas in docs/openapi.yaml (enforced by models_spec_test.go).
package models

import (
	"encoding/json"
	"time"
)

// OwnerRef is who added an item.
type OwnerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SourceRef is where a synced item came from (provenance).
type SourceRef struct {
	Provider       string     `json:"provider"`
	ConnectionID   string     `json:"connection_id,omitempty"`
	ConnectionName string     `json:"connection_name,omitempty"`
	URL            string     `json:"url,omitempty"`
	Author         string     `json:"author,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
	SyncedAt       *time.Time `json:"synced_at,omitempty"`
	Syncing        bool       `json:"syncing"`
}

// DocumentMeta is ownership, access settings, original file metadata and
// processing state, shared by Document and DocumentCard.
type DocumentMeta struct {
	Owner             *OwnerRef  `json:"owner"`
	Visibility        string     `json:"visibility"`
	Sensitivity       string     `json:"sensitivity"`
	SourceType        string     `json:"source_type,omitempty"`
	OriginalFilename  string     `json:"original_filename,omitempty"`
	MimeType          string     `json:"mime_type,omitempty"`
	SizeBytes         *int64     `json:"size_bytes,omitempty"`
	SpaceID           string     `json:"space_id,omitempty"`
	FailureReason     string     `json:"failure_reason,omitempty"`
	EnrichmentWarning string     `json:"enrichment_warning,omitempty"`
	LastError         string     `json:"last_error,omitempty"`
	RetryAt           *time.Time `json:"retry_at,omitempty"`
	Attempts          int        `json:"attempts,omitempty"`
	MaxAttempts       int        `json:"max_attempts,omitempty"`
}

// Document is a knowledge item.
type Document struct {
	ID              string     `json:"id"`
	OrgID           string     `json:"org_id"`
	Title           string     `json:"title"`
	Status          string     `json:"status"`
	ContentHash     string     `json:"content_hash"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	Tags            []string   `json:"tags"`
	SourceURL       string     `json:"source_url,omitempty"`
	ThumbnailURL    string     `json:"thumbnail_url,omitempty"`
	ContentEditable bool       `json:"content_editable"`
	CanEdit         bool       `json:"can_edit"`
	CanDelete       bool       `json:"can_delete"`
	IsOwner         bool       `json:"is_owner"`
	Source          *SourceRef `json:"source,omitempty"`
	DocumentMeta
}

// DocumentCard is a document with its summary and reading stats.
type DocumentCard struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Status          string    `json:"status"`
	Summary         string    `json:"summary,omitempty"`
	SourceURL       string    `json:"source_url,omitempty"`
	ThumbnailURL    string    `json:"thumbnail_url,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	WordCount       int       `json:"word_count,omitempty"`
	ConnectionCount int       `json:"connection_count,omitempty"`
	Tags            []string  `json:"tags"`
	DocumentMeta
}

// PageMeta is limit/offset paging. HasMore: request Offset+Limit next.
type PageMeta struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	Count   int  `json:"count"`
	HasMore bool `json:"has_more"`
}

// DocumentText is a document's full extracted text.
type DocumentText struct {
	DocumentID string `json:"document_id"`
	Text       string `json:"text"`
}

// DocumentContent is a note's saved content.
type DocumentContent struct {
	DocumentID  string          `json:"document_id"`
	PlainText   string          `json:"plain_text"`
	ContentJSON json.RawMessage `json:"content_json"`
}

// ContentUpdate replaces a note's content.
type ContentUpdate struct {
	PlainText   string          `json:"plain_text"`
	ContentJSON json.RawMessage `json:"content_json,omitempty"`
}

// ContentUpdateResult confirms a note save.
type ContentUpdateResult struct {
	ID              string    `json:"id"`
	UpdatedAt       time.Time `json:"updated_at"`
	PreviousVersion int       `json:"previous_version,omitempty"`
}

// SearchFilters narrows retrieval before each arm's top-K is taken, not after.
// Within a field the values are alternatives (OR); across fields they all apply
// (AND); an absent field means no opinion.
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

// SearchQueryRequest is a retrieval query.
type SearchQueryRequest struct {
	Query   string         `json:"query"`
	Mode    string         `json:"mode,omitempty"`
	Filters *SearchFilters `json:"filters,omitempty"`
}

// SearchResult is a retrieved passage.
type SearchResult struct {
	ChunkID    string `json:"chunk_id"`
	DocumentID string `json:"document_id"`
	// Title and URL identify the item the passage came from; a passage alone
	// is not a citable result.
	Title           string     `json:"title"`
	URL             string     `json:"url"`
	Text            string     `json:"text"`
	Method          string     `json:"method"`
	SemanticScore   float64    `json:"semantic_score"`
	KeywordScore    float64    `json:"keyword_score"`
	GraphScore      float64    `json:"graph_score"`
	FreshnessScore  float64    `json:"freshness_score"`
	ConfidenceScore float64    `json:"confidence_score"`
	FinalScore      float64    `json:"final_score"`
	Source          *SourceRef `json:"source,omitempty"`
}

// AskRequest is a question.
type AskRequest struct {
	Question       string         `json:"question"`
	Mode           string         `json:"mode,omitempty"`
	Sources        string         `json:"sources,omitempty"` // knowledge (default), web, both
	DocumentID     string         `json:"document_id,omitempty"`
	ConversationID string         `json:"conversation_id,omitempty"`
	Filters        *SearchFilters `json:"filters,omitempty"`
}

// Answer is a grounded answer; Evidence are its citations.
type Answer struct {
	Answer               string          `json:"answer"`
	Confidence           float64         `json:"confidence"`
	SearchMode           string          `json:"search_mode"`
	PromptVersion        string          `json:"prompt_version"`
	ModelVersion         string          `json:"model_version"`
	RetrievalVersion     string          `json:"retrieval_version"`
	ProcessingTimeMs     int             `json:"processing_time_ms"`
	Evidence             []SearchResult  `json:"evidence"`
	HistoryID            string          `json:"history_id"`
	Suggestions          []string        `json:"suggestions"`
	InsufficientEvidence bool            `json:"insufficient_evidence,omitempty"`
	Context              json.RawMessage `json:"context,omitempty"`
}

// ExportRequest selects what to export (empty: everything readable).
type ExportRequest struct {
	DocIDs []string `json:"doc_ids,omitempty"`
}

// ExportBundle is a portable knowledge bundle.
type ExportBundle struct {
	BundleVersion string           `json:"bundle_version"`
	ExportedAt    time.Time        `json:"exported_at"`
	Source        BundleSource     `json:"source"`
	Documents     []BundleDocument `json:"documents"`
}

// BundleSource is the exporting workspace.
type BundleSource struct {
	OrgID string `json:"org_id"`
}

// BundleDocument is one exported item.
type BundleDocument struct {
	Title         string           `json:"title"`
	SourceURL     string           `json:"source_url,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	Summary       string           `json:"summary,omitempty"`
	Content       string           `json:"content"`
	Entities      []BundleEntity   `json:"entities,omitempty"`
	Relationships []BundleRelation `json:"relationships,omitempty"`
	Citations     []BundleCitation `json:"citations,omitempty"`
}

// BundleEntity is an entity extracted from an item.
type BundleEntity struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

// BundleRelation links two entities.
type BundleRelation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// BundleCitation is a supporting passage.
type BundleCitation struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence,omitempty"`
}

// UploadMetadata describes an uploaded file.
type UploadMetadata struct {
	Filename       string `json:"filename"`
	MimeType       string `json:"mime_type"`
	Size           int64  `json:"size"`
	ContentHash    string `json:"content_hash"`
	WordCount      int    `json:"word_count"`
	CharacterCount int    `json:"character_count"`
	PageCount      int    `json:"page_count"`
}

// UploadResult is the outcome of an upload. Duplicate: ID is the existing item.
type UploadResult struct {
	ID          string         `json:"id"`
	Status      string         `json:"status"`
	JobID       string         `json:"job_id"`
	Duplicate   bool           `json:"duplicate"`
	Reprocessed bool           `json:"reprocessed,omitempty"`
	Metadata    UploadMetadata `json:"metadata"`
	CreatedAt   time.Time      `json:"created_at"`
}

// CaptureRequest captures a URL.
type CaptureRequest struct {
	URL        string   `json:"url"`
	Depth      string   `json:"depth,omitempty"` // concise | detailed | full-notes
	Tags       []string `json:"tags,omitempty"`
	Visibility string   `json:"visibility,omitempty"` // workspace | private
}

// CaptureResult is a queued capture. Duplicate: the URL was captured before.
type CaptureResult struct {
	DocumentID string `json:"document_id"`
	JobID      string `json:"job_id"`
	Status     string `json:"status"`
	Duplicate  bool   `json:"duplicate"`
}

// Connector is a natively connected source.
type Connector struct {
	ID           string     `json:"id"`
	OrgID        string     `json:"org_id"`
	Name         string     `json:"name"`
	ProviderName string     `json:"provider_name"`
	State        string     `json:"state"`
	SyncPolicy   string     `json:"sync_policy"`
	Enabled      bool       `json:"enabled"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`
	CreatedBy    *string    `json:"created_by,omitempty"`
	UpdatedBy    *string    `json:"updated_by,omitempty"`
}

// Connection is a source connected through the connector hub.
type Connection struct {
	ID           string    `json:"id"`
	Integration  string    `json:"integration"`
	Provider     string    `json:"provider"`
	Name         string    `json:"name"`
	State        string    `json:"state"`
	ConnectionID string    `json:"connection_id"`
	ConnectedBy  *string   `json:"connected_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Sync         *SyncInfo `json:"sync,omitempty"`
}

// SyncInfo is a connection's sync configuration and last run.
type SyncInfo struct {
	Syncable bool           `json:"syncable"`
	Policy   string         `json:"policy"`
	Config   map[string]any `json:"config"`
	Settings []SyncSetting  `json:"settings"`
	Last     *LastSync      `json:"last,omitempty"`
}

// SyncSetting is a configuration key the source reads.
type SyncSetting struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Help     string `json:"help"`
	Required bool   `json:"required"`
	List     bool   `json:"list,omitempty"`
}

// LastSync is the most recent sync run.
type LastSync struct {
	State          string     `json:"state"`
	ItemsProcessed int        `json:"items_processed"`
	ItemsFailed    int        `json:"items_failed"`
	Error          string     `json:"error,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// Sources is every connected source: native connectors and hub connections.
type Sources struct {
	Connectors  []Connector  `json:"connectors"`
	Connections []Connection `json:"connections"`
}
