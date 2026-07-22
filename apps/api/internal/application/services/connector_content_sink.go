package services

import (
	"context"
	"fmt"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ConnectorContentSink implements the connector engine's ContentSink: it
// feeds canonical content pulled by providers (GitHub READMEs, issues, …)
// through the standard ingestion pipeline, so connector content becomes
// documents → evidence → extraction jobs → knowledge graph exactly like an
// uploaded file. Content-hash dedup drops unchanged re-syncs.
type ConnectorContentSink struct {
	ingestion *DocumentIngestionService
}

func NewConnectorContentSink(ingestion *DocumentIngestionService) *ConnectorContentSink {
	return &ConnectorContentSink{ingestion: ingestion}
}

func (s *ConnectorContentSink) IngestText(ctx context.Context, orgID, provider, filename, content string) error {
	_, err := s.IngestTextWithID(ctx, orgID, provider, filename, content)
	return err
}

// IngestTextWithID is IngestText plus the resulting document's id, for callers
// (meetings) that need to act on the specific document just created — e.g.
// tagging it — rather than only knowing the ingest succeeded.
func (s *ConnectorContentSink) IngestTextWithID(ctx context.Context, orgID, provider, filename, content string) (string, error) {
	// Engage the owning tenant: connector syncs run in background goroutines
	// with no request identity, and under RLS the ingestion writes would
	// otherwise be invisible to the org that owns the connector.
	if orgUUID, err := uuid.Parse(orgID); err == nil {
		ctx = postgres.WithOrgID(ctx, orgUUID)
	}

	src := &sources.ConnectorSource{
		OrgID:    orgID,
		Filename: filename,
		Content:  content,
		Source:   provider,
	}
	resp, err := s.ingestion.Ingest(ctx, src)
	if err != nil {
		return "", fmt.Errorf("connector ingest %q: %w", filename, err)
	}
	return resp.ID, nil
}
