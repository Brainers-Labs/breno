package dto

import "time"

// UploadRequest holds parsed multipart form fields for the upload handler
type UploadRequest struct {
	OrgID       string
	Filename    string
	ContentType string
	Size        int64
}

// DocumentMetadataResponse describes extracted file attributes returned in API responses
type DocumentMetadataResponse struct {
	Filename       string `json:"filename"`
	MIMEType       string `json:"mime_type"`
	Size           int64  `json:"size"`
	ContentHash    string `json:"content_hash"`
	WordCount      int    `json:"word_count"`
	CharacterCount int    `json:"character_count"`
	PageCount      int    `json:"page_count"`
}

// UploadResponse is the JSON payload returned after a successful upload
type UploadResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	JobID  string `json:"job_id"`
	// Duplicate is true when the org already held these exact bytes: ID is
	// the existing document and nothing new was stored. Clients say
	// "Already in your knowledge" instead of "added".
	Duplicate bool `json:"duplicate"`
	// Reprocessed is true when the bytes matched an existing document whose
	// processing had failed: that document (ID) was re-queued instead.
	Reprocessed bool                     `json:"reprocessed,omitempty"`
	Metadata    DocumentMetadataResponse `json:"metadata"`
	CreatedAt   time.Time                `json:"created_at"`
}

// DocumentResponse is the JSON payload returned for GET document queries
type DocumentResponse struct {
	ID           string    `json:"id"`
	OrgID        string    `json:"org_id"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	ContentHash  string    `json:"content_hash"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Tags         []string  `json:"tags"`
	SourceURL    string    `json:"source_url,omitempty"`
	ThumbnailURL string    `json:"thumbnail_url,omitempty"`
	// ContentEditable is true for plain markdown/text-sourced documents —
	// the ones the block editor can open (see contentEditable in the
	// document handler). Read-only captures/uploads (PDF, DOCX, URL) don't
	// show an editable Reader tab.
	ContentEditable bool `json:"content_editable"`
	// CanEdit / CanDelete: what the caller may do to this item under the
	// knowledge write rule (spaces.WriteRule), so clients can hide controls
	// the server would refuse. Set on single-document reads only.
	CanEdit   bool `json:"can_edit"`
	CanDelete bool `json:"can_delete"`
	ProcessingInfo
}

// ProcessingInfo explains a document's processing outcome beyond its status
// (embedded, so the fields sit flat next to "status"):
//
//   - status "failed": FailureReason says why; Retry re-runs the full path.
//   - status "queued" after a transient failure: RetryAt is the next automatic
//     attempt and LastError the failure it is retrying.
//   - status "completed" with EnrichmentWarning: the item is searchable
//     (chunks are embedded) but entity/summary/tag enrichment failed or was
//     partial. Absent warning = fully enriched.
type ProcessingInfo struct {
	FailureReason     string     `json:"failure_reason,omitempty"`
	EnrichmentWarning string     `json:"enrichment_warning,omitempty"`
	LastError         string     `json:"last_error,omitempty"`
	RetryAt           *time.Time `json:"retry_at,omitempty"`
	Attempts          int        `json:"attempts,omitempty"`
	MaxAttempts       int        `json:"max_attempts,omitempty"`
}

// SharedDocumentResponse is the public, no-auth payload for a shared library
// item (item 8) — deliberately narrower than DocumentResponse: no org_id,
// no internal storage/content-hash fields, just enough for a read-only page.
type SharedDocumentResponse struct {
	Title     string    `json:"title"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	Text      string    `json:"text"`
}

// DeleteResponse confirms soft-delete operations
type DeleteResponse struct {
	Message string `json:"message"`
}

// StatusResponse returns the current processing status of a document
type StatusResponse struct {
	DocumentID        string     `json:"document_id"`
	Status            string     `json:"status"`
	JobID             string     `json:"job_id,omitempty"`
	LastError         string     `json:"last_error,omitempty"`
	FailureReason     string     `json:"failure_reason,omitempty"`
	EnrichmentWarning string     `json:"enrichment_warning,omitempty"`
	RetryAt           *time.Time `json:"retry_at,omitempty"`
	Attempts          int        `json:"attempts,omitempty"`
	MaxAttempts       int        `json:"max_attempts,omitempty"`
}
