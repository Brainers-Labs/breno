package sources

import (
	"context"
	"io"
)

// AcquisitionRequest encapsulates a document acquisition payload regardless of source
type AcquisitionRequest struct {
	OrgID       string
	Filename    string
	ContentType string
	Size        int64
	Source      string // "upload", "gdrive", "slack", "notion", "confluence", "github", "email"
	Reader      io.Reader
}

// DocumentSource abstracts any document acquisition source.
// Today we only implement upload_source.go but future connectors
// (Google Drive, Slack, Notion, GitHub, Confluence, Email) will implement this interface.
type DocumentSource interface {
	Acquire(ctx context.Context) (*AcquisitionRequest, error)
	SourceName() string
}
