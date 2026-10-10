package services

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/provenance"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// ConnectorContentSink implements the connector engine's ContentSink: it
// feeds canonical content pulled by providers (GitHub READMEs, issues, …)
// through the standard ingestion pipeline, so connector content becomes
// documents → evidence → extraction jobs → knowledge graph exactly like an
// uploaded file.
//
// With a provenance store (SetProvenanceStore), every synced item is keyed
// by (connection, external id): a first sync creates it with full
// provenance, an edit at the source updates the same item (previous text
// kept as a version, re-indexed), an unchanged re-sync only refreshes its
// source timestamp, and a deletion at the source moves it to the trash.
type ConnectorContentSink struct {
	ingestion *DocumentIngestionService
	items     *provenance.Store
}

func NewConnectorContentSink(ingestion *DocumentIngestionService) *ConnectorContentSink {
	return &ConnectorContentSink{ingestion: ingestion}
}

// SetProvenanceStore enables provenance, update and delete propagation for
// synced items (IngestItem, ReconcileListing).
func (s *ConnectorContentSink) SetProvenanceStore(st *provenance.Store) { s.items = st }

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

// IngestItem brings one synced item into knowledge, or applies its
// deletion. See the type comment for the rules.
func (s *ConnectorContentSink) IngestItem(ctx context.Context, orgID string, item domain.SourceItem) (domain.ItemOutcome, error) {
	if s.items == nil || item.ConnectionID == "" || item.ExternalID == "" {
		// No provenance available: the legacy content-hash path.
		if item.Deleted || strings.TrimSpace(item.Content) == "" {
			return domain.ItemSkipped, nil
		}
		if _, err := s.IngestTextWithID(ctx, orgID, item.Provider, itemFilename(item.ExternalID), item.Content); err != nil {
			return "", err
		}
		return domain.ItemCreated, nil
	}
	org, err := uuid.Parse(orgID)
	if err != nil {
		return "", fmt.Errorf("connector item: bad org id %q", orgID)
	}
	ctx = postgres.WithOrgID(ctx, org)

	if item.Deleted {
		n, err := s.items.TrashDeleted(ctx, orgID, item.ConnectionID, item.ExternalID)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return domain.ItemSkipped, nil
		}
		return domain.ItemTrashed, nil
	}
	if strings.TrimSpace(item.Content) == "" {
		return domain.ItemSkipped, nil
	}

	fields := provenance.Fields{
		Provider: item.Provider, ObjectType: item.ObjectType, Title: item.Title,
		SourceURL: item.SourceURL, Author: item.Author,
		CreatedAt: item.SourceCreatedAt, UpdatedAt: item.SourceUpdatedAt,
	}
	existing, err := s.items.Find(ctx, orgID, item.ConnectionID, item.ExternalID)
	if err != nil {
		return "", err
	}
	if existing == nil {
		err := s.create(ctx, orgID, item)
		if err == nil {
			return domain.ItemCreated, nil
		}
		// A concurrent sync of the same connection created it first: update
		// that one instead of failing.
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			return "", err
		}
		if existing, err = s.items.Find(ctx, orgID, item.ConnectionID, item.ExternalID); err != nil || existing == nil {
			return "", fmt.Errorf("connector item %s: %w", item.ExternalID, err)
		}
	}

	if existing.Trashed {
		if existing.DeletionReason != provenance.ReasonSourceDeleted {
			// A person (or a connection removal) put it in the trash: a
			// re-sync must not bring it back.
			return domain.ItemSkipped, nil
		}
		// Deleted at the source earlier and back there now.
		if err := s.items.Revive(ctx, orgID, existing.ID); err != nil {
			return "", err
		}
	}

	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(item.Content)))
	if hash == existing.ContentHash {
		if err := s.items.Touch(ctx, orgID, existing.ID, fields); err != nil {
			return "", err
		}
		if existing.Trashed {
			return domain.ItemUpdated, nil
		}
		return domain.ItemUnchanged, nil
	}

	// Edited at the source: keep the text it replaces as a version, then
	// re-ingest in place (same item id, re-indexed).
	prev, err := s.ingestion.ExtractedText(ctx, existing.ID)
	if err != nil {
		prev = ""
	}
	if strings.TrimSpace(prev) != "" {
		if _, err := s.items.SaveVersion(ctx, orgID, existing.ID, prev); err != nil {
			return "", err
		}
	}
	rc, err := s.ingestion.ReplaceContent(ctx, existing.ID, &sources.ConnectorSource{
		OrgID: orgID, Filename: itemFilename(item.ExternalID), Content: item.Content, Source: item.Provider,
	})
	if err != nil {
		return "", fmt.Errorf("connector item %s: %w", item.ExternalID, err)
	}
	if err := s.items.ApplyContentUpdate(ctx, orgID, existing.ID, provenance.ContentUpdate{
		ContentHash: rc.ContentHash, StoragePath: rc.StoragePath, SizeBytes: rc.SizeBytes,
	}, fields); err != nil {
		return "", err
	}
	return domain.ItemUpdated, nil
}

// create ingests a first-seen item with its provenance.
func (s *ConnectorContentSink) create(ctx context.Context, orgID string, item domain.SourceItem) error {
	ctx = docattr.WithProvenance(ctx, docattr.Provenance{
		ConnectionID: item.ConnectionID, Provider: item.Provider, ObjectType: item.ObjectType,
		ExternalID: item.ExternalID, Title: item.Title, SourceURL: item.SourceURL, Author: item.Author,
		CreatedAt: item.SourceCreatedAt, UpdatedAt: item.SourceUpdatedAt,
	})
	if _, err := s.ingestion.Ingest(ctx, &sources.ConnectorSource{
		OrgID: orgID, Filename: itemFilename(item.ExternalID), Content: item.Content, Source: item.Provider,
	}); err != nil {
		return fmt.Errorf("connector ingest %q: %w", item.ExternalID, err)
	}
	return nil
}

// ReconcileListing trashes the connection's items of objectType missing from
// a COMPLETE listing of the source (see provenance.Store.Reconcile).
func (s *ConnectorContentSink) ReconcileListing(ctx context.Context, orgID, connectionID, objectType string, seen []string) (int, error) {
	if s.items == nil {
		return 0, nil
	}
	return s.items.Reconcile(ctx, orgID, connectionID, objectType, seen)
}

// itemFilename keeps a connector external id within the ingestion
// pipeline's filename rules (alphanumerics, dash, underscore) as a .md file.
func itemFilename(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	name := b.String()
	if name == "" {
		name = "connector-item"
	}
	if len(name) > 180 {
		name = name[:180]
	}
	return name + ".md"
}
