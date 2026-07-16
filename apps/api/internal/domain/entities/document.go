package entities

import "time"

type Document struct {
	ID          string     `json:"id"`
	OrgID       string     `json:"org_id"`
	SourceID    *string    `json:"source_id,omitempty"`
	Title       string     `json:"title"`
	ContentHash string     `json:"content_hash"`
	StoragePath string     `json:"storage_path"`
	Status      string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	SourceURL       *string    `json:"source_url,omitempty"`
	CaptureMetadata *string    `json:"capture_metadata,omitempty"`
}
