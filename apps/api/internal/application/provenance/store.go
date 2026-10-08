// Package provenance keeps synced knowledge items traceable to, and in step
// with, their source (M5):
//
//   - every item a connection syncs records the connection, its id, link,
//     author and timestamps at the source (documents.connection_id,
//     external_id, source_* — migration 091);
//   - an item edited at the source is updated in place, the previous text
//     kept as a version (Find, ApplyContentUpdate, SaveVersion);
//   - an item deleted at the source — reported as a tombstone, or missing
//     from a COMPLETE listing — moves to the trash, restorable for 30 days
//     (TrashDeleted, Reconcile);
//   - removing a connection keeps its items as owned knowledge (detached) or
//     trashes them, as the person chooses (RemoveConnection);
//   - documents and answer citations show where an item came from (Lookup).
package provenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Deletion reasons (documents.deletion_reason) for items no person trashed.
const (
	ReasonSourceDeleted     = "source_deleted"
	ReasonConnectionRemoved = "connection_removed"
)

// Sync states (documents.sync_state).
const (
	StateSynced   = "synced"
	StateDetached = "detached"
)

// Store reads and writes item provenance in Postgres.
type Store struct {
	pg *postgres.Client
}

func NewStore(pg *postgres.Client) *Store { return &Store{pg: pg} }

func scope(ctx context.Context, orgID string) context.Context {
	if org, err := uuid.Parse(orgID); err == nil {
		return postgres.ScopeToOrg(ctx, org)
	}
	return ctx
}

// Fields is what a sync knows about an item at its source.
type Fields struct {
	Provider   string
	ObjectType string
	Title      string
	SourceURL  string
	Author     string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Existing is the Breno item a connection already holds for an external id.
type Existing struct {
	ID          string
	ContentHash string
	Trashed     bool
	// DeletionReason is set when no person trashed it (source deleted,
	// connection removed).
	DeletionReason string
	SyncState      string
}

// Find returns the item (connection, externalID) maps to: the live one, else
// the most recently trashed one; nil when the connection never synced it.
func (s *Store) Find(ctx context.Context, orgID, connectionID, externalID string) (*Existing, error) {
	ctx = scope(ctx, orgID)
	var e Existing
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT id::text, content_hash, deleted_at IS NOT NULL, COALESCE(deletion_reason, ''), COALESCE(sync_state, '')
		FROM documents
		WHERE org_id = $1 AND connection_id = $2 AND external_id = $3
		ORDER BY deleted_at IS NOT NULL, deleted_at DESC NULLS FIRST
		LIMIT 1`, orgID, connectionID, externalID).
		Scan(&e.ID, &e.ContentHash, &e.Trashed, &e.DeletionReason, &e.SyncState)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("provenance: find item: %w", err)
	}
	return &e, nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Touch records that an unchanged item was seen at its source again: its
// link, author and source timestamp are refreshed, its content is not.
func (s *Store) Touch(ctx context.Context, orgID, docID string, f Fields) error {
	ctx = scope(ctx, orgID)
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET
		  source_url        = COALESCE($3, source_url),
		  source_author     = COALESCE($4, source_author),
		  source_updated_at = COALESCE($5, source_updated_at),
		  source_synced_at  = now(),
		  sync_state        = 'synced'
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		docID, orgID, nullText(f.SourceURL), nullText(f.Author), nullTime(f.UpdatedAt))
	if err != nil {
		return fmt.Errorf("provenance: touch item: %w", err)
	}
	return nil
}

// ContentUpdate is a new version of an item's content (see
// services.DocumentIngestionService.ReplaceContent).
type ContentUpdate struct {
	ContentHash string
	StoragePath string
	SizeBytes   int64
}

// ApplyContentUpdate points an item at its new content and refreshes its
// title and provenance — after an edit at the source.
func (s *Store) ApplyContentUpdate(ctx context.Context, orgID, docID string, u ContentUpdate, f Fields) error {
	ctx = scope(ctx, orgID)
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET
		  content_hash      = $3,
		  storage_path      = $4,
		  size_bytes        = $5,
		  title             = COALESCE($6, title),
		  source_url        = COALESCE($7, source_url),
		  source_author     = COALESCE($8, source_author),
		  source_updated_at = COALESCE($9, source_updated_at),
		  source_synced_at  = now(),
		  sync_state        = 'synced',
		  updated_at        = now()
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		docID, orgID, u.ContentHash, u.StoragePath, u.SizeBytes, nullText(truncate(f.Title, 500)),
		nullText(f.SourceURL), nullText(f.Author), nullTime(f.UpdatedAt))
	if err != nil {
		return fmt.Errorf("provenance: update item: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("provenance: update item %s: not found", docID)
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// SaveVersion keeps text as the item's next version (the text it had
// before its source changed). No person edited it: edited_by is NULL.
func (s *Store) SaveVersion(ctx context.Context, orgID, docID, text string) (int, error) {
	ctx = scope(ctx, orgID)
	var v int
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO document_versions (org_id, doc_id, version, text)
		VALUES ($1, $2, COALESCE((SELECT max(version) FROM document_versions WHERE doc_id = $2), 0) + 1, $3)
		RETURNING version`, orgID, docID, text).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("provenance: save version: %w", err)
	}
	return v, nil
}

// Revive brings back an item the sync trashed because it was deleted at its
// source, now that it exists there again. Items a person trashed stay in the
// trash (the caller checks DeletionReason).
func (s *Store) Revive(ctx context.Context, orgID, docID string) error {
	ctx = scope(ctx, orgID)
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET deleted_at = NULL, deleted_by = NULL, deletion_reason = NULL, updated_at = now()
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NOT NULL AND deletion_reason = 'source_deleted'`,
		docID, orgID)
	if err != nil {
		return fmt.Errorf("provenance: revive item: %w", err)
	}
	return nil
}

// TrashDeleted moves the live item (connection, externalID) to the trash
// because it was deleted at its source. Detached items are left alone.
// Returns how many items were trashed (0 or 1).
func (s *Store) TrashDeleted(ctx context.Context, orgID, connectionID, externalID string) (int, error) {
	ctx = scope(ctx, orgID)
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET deleted_at = now(), deleted_by = NULL, deletion_reason = 'source_deleted'
		WHERE org_id = $1 AND connection_id = $2 AND external_id = $3
		  AND deleted_at IS NULL AND COALESCE(sync_state, 'synced') <> 'detached'`,
		orgID, connectionID, externalID)
	if err != nil {
		return 0, fmt.Errorf("provenance: trash deleted item: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ErrEmptyListing: a "complete" listing with no items is refused — an empty
// answer is far more often a lost permission or a misconfigured scope than a
// source that really deleted everything.
var ErrEmptyListing = errors.New("provenance: refusing to reconcile against an empty listing")

// Reconcile trashes the connection's live, synced items of objectType that
// are missing from seen — the external ids of a COMPLETE listing of the
// source. Callers must only pass a listing the provider enumerated in full
// in a successful run (domain.SyncResult.ListingComplete); a partial or
// failed listing must never reach here.
func (s *Store) Reconcile(ctx context.Context, orgID, connectionID, objectType string, seen []string) (int, error) {
	if len(seen) == 0 {
		return 0, ErrEmptyListing
	}
	ctx = scope(ctx, orgID)
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET deleted_at = now(), deleted_by = NULL, deletion_reason = 'source_deleted'
		WHERE org_id = $1 AND connection_id = $2 AND source_object_type = $3
		  AND external_id IS NOT NULL AND NOT (external_id = ANY($4::text[]))
		  AND deleted_at IS NULL AND COALESCE(sync_state, 'synced') <> 'detached'`,
		orgID, connectionID, objectType, seen)
	if err != nil {
		return 0, fmt.Errorf("provenance: reconcile: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// RemoveConnection settles a removed connection's items. keepItems: they
// stay as owned knowledge, detached (no longer synced, never trashed by a
// sync; provenance kept). Otherwise they move to the trash (restorable for
// 30 days), deleted_by the person who removed the connection.
func (s *Store) RemoveConnection(ctx context.Context, orgID, connectionID, actorID string, keepItems bool) (int, error) {
	ctx = scope(ctx, orgID)
	var q string
	args := []any{orgID, connectionID}
	if keepItems {
		q = `UPDATE documents SET sync_state = 'detached'
			WHERE org_id = $1 AND connection_id = $2 AND deleted_at IS NULL`
	} else {
		q = `UPDATE documents SET deleted_at = now(), deleted_by = $3::uuid, deletion_reason = 'connection_removed'
			WHERE org_id = $1 AND connection_id = $2 AND deleted_at IS NULL`
		var actor any
		if u, err := uuid.Parse(actorID); err == nil && u != uuid.Nil {
			actor = u
		}
		args = append(args, actor)
	}
	tag, err := s.pg.Pool.Exec(ctx, q, args...)
	if err != nil {
		return 0, fmt.Errorf("provenance: remove connection: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
