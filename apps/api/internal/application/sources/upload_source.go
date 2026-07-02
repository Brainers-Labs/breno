package sources

import (
	"context"
	"fmt"
	"io"
)

// UploadSource wraps an HTTP multipart file upload into an AcquisitionRequest
type UploadSource struct {
	orgID       string
	filename    string
	contentType string
	size        int64
	reader      io.Reader
}

func NewUploadSource(orgID, filename, contentType string, size int64, reader io.Reader) DocumentSource {
	return &UploadSource{
		orgID:       orgID,
		filename:    filename,
		contentType: contentType,
		size:        size,
		reader:      reader,
	}
}

func (s *UploadSource) SourceName() string {
	return "upload"
}

func (s *UploadSource) Acquire(ctx context.Context) (*AcquisitionRequest, error) {
	if s.reader == nil {
		return nil, fmt.Errorf("upload source has no reader attached")
	}
	return &AcquisitionRequest{
		OrgID:       s.orgID,
		Filename:    s.filename,
		ContentType: s.contentType,
		Size:        s.size,
		Source:      s.SourceName(),
		Reader:      s.reader,
	}, nil
}
