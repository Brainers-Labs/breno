package sources

import (
	"context"
	"fmt"
	"strings"
)

// ConnectorSource adapts a canonical item pulled by a connector provider
// (GitHub README, Slack thread, Notion page…) into the standard ingestion
// pipeline: the same validate → hash → dedup → store → extract → queue path
// an uploaded file takes. Content-hash dedup means re-syncs of unchanged
// content are dropped instead of duplicated.
type ConnectorSource struct {
	OrgID    string
	Filename string // must carry an accepted extension (.md/.txt)
	Content  string
	Source   string // provider name, e.g. "github"
}

func (s *ConnectorSource) Acquire(ctx context.Context) (*AcquisitionRequest, error) {
	if strings.TrimSpace(s.Content) == "" {
		return nil, fmt.Errorf("connector source: empty content for %q", s.Filename)
	}
	return &AcquisitionRequest{
		OrgID:       s.OrgID,
		Filename:    s.Filename,
		ContentType: "text/markdown",
		Size:        int64(len(s.Content)),
		Source:      s.Source,
		Reader:      strings.NewReader(s.Content),
	}, nil
}

func (s *ConnectorSource) SourceName() string { return s.Source }
