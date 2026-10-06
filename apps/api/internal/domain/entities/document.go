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
}
