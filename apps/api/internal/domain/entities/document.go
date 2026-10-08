package entities

import "time"

type Document struct {
	ID              string     `json:"id"`
	OrgID           string     `json:"org_id"`
	SourceID        *string    `json:"source_id,omitempty"`
	Title           string     `json:"title"`
	ContentHash     string     `json:"content_hash"`
	StoragePath     string     `json:"storage_path"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	SourceURL       *string    `json:"source_url,omitempty"`
	CaptureMetadata *string    `json:"capture_metadata,omitempty"`
	// ThumbnailURL points at the source's own image (og:image, video still,
	// podcast artwork). It is what makes a card legible at a glance.
	ThumbnailURL *string `json:"thumbnail_url,omitempty"`
	// Tags are free-text labels set at capture time or edited from the card
	// detail view. Never nil in practice (the column defaults to '{}').
	Tags        []string `json:"tags"`
	Sensitivity string   `json:"sensitivity,omitempty"`
	// CreatedBy is the user who added the item (nil: legacy or a connector
	// item whose connection has no known creator). Owners may always delete
	// their own items (spaces.WriteRule).
	CreatedBy *string `json:"created_by,omitempty"`
	// Visibility is "workspace" (default) or "private" — a private item is
	// readable by CreatedBy only (spaces.DocReadPredicate).
	Visibility string `json:"visibility,omitempty"`
	// Original file metadata, recorded at creation.
	OriginalFilename *string `json:"original_filename,omitempty"`
	MimeType         *string `json:"mime_type,omitempty"`
	SizeBytes        *int64  `json:"size_bytes,omitempty"`
	// SourceType: upload|note|link|meeting|voice|photo|import|connector.
	SourceType *string `json:"source_type,omitempty"`
	SpaceID    *string `json:"space_id,omitempty"`
	// Source provenance of a synced item, written on create only (M5; read
	// back through provenance.Store.Lookup, not the shared column list).
	Provenance *SourceProvenance `json:"-"`
}

// SourceProvenance is where a synced item came from (documents.connection_id,
// external_id, source_* columns).
type SourceProvenance struct {
	ConnectionID string
	Provider     string
	ObjectType   string
	ExternalID   string
	Author       string
	CreatedAt    *time.Time
	UpdatedAt    *time.Time
}
