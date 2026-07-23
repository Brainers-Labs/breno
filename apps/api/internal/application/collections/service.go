// Package collections implements user-curated groups of library items
// (PE audit item 1b) — "put these notes in a folder", scoped to the user who
// created them. Deliberately separate from the spaces package: spaces are an
// org-wide visibility/access-control primitive gated to admins (ADR-010),
// the wrong shape for a personal organizing tool any user should have.
package collections

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/jackc/pgx/v5"
)

// Collection is a named group of documents belonging to one user.
type Collection struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	DocCount  int       `json:"doc_count"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Service struct {
	pg *postgres.Client
}

func NewService(pg *postgres.Client) *Service {
	return &Service{pg: pg}
}

// Create makes a new, empty collection for userID.
func (s *Service) Create(ctx context.Context, orgID, userID, name string) (*Collection, error) {
	if name == "" {
		return nil, fmt.Errorf("collections: name is required")
	}
	var c Collection
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO collections (org_id, user_id, name)
		VALUES ($1, $2, $3)
		RETURNING id, name, created_at, updated_at`,
		orgID, userID, name,
	).Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("collections: create: %w", err)
	}
	return &c, nil
}

// List returns userID's own collections in the org, with a document count
// each — scoped to the user, not the whole org, since these are personal
// folders, not a shared org taxonomy.
func (s *Service) List(ctx context.Context, orgID, userID string) ([]*Collection, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT c.id, c.name, c.created_at, c.updated_at,
		       (SELECT count(*) FROM collection_documents cd WHERE cd.collection_id = c.id)
		FROM collections c
		WHERE c.org_id = $1 AND c.user_id = $2
		ORDER BY c.updated_at DESC`,
		orgID, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("collections: list: %w", err)
	}
	defer rows.Close()

	var out []*Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt, &c.DocCount); err != nil {
			return nil, err
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}

// Rename changes a collection's name — scoped to the owning user so one
// user can't rename another's folder even within the same org.
func (s *Service) Rename(ctx context.Context, orgID, userID, collectionID, name string) error {
	if name == "" {
		return fmt.Errorf("collections: name is required")
	}
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE collections SET name = $1, updated_at = now()
		WHERE id = $2 AND org_id = $3 AND user_id = $4`,
		name, collectionID, orgID, userID,
	)
	if err != nil {
		return fmt.Errorf("collections: rename: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// Delete removes a collection (and its membership rows, via cascade) —
// never the documents themselves.
func (s *Service) Delete(ctx context.Context, orgID, userID, collectionID string) error {
	tag, err := s.pg.Pool.Exec(ctx, `
		DELETE FROM collections WHERE id = $1 AND org_id = $2 AND user_id = $3`,
		collectionID, orgID, userID,
	)
	if err != nil {
		return fmt.Errorf("collections: delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// AddDocument adds docID to a collection the caller owns — ownership is
// re-checked here (not just trusted from a prior List call) so a stale or
// guessed collection id from another user can't be written to.
func (s *Service) AddDocument(ctx context.Context, orgID, userID, collectionID, docID string) error {
	if !s.owns(ctx, orgID, userID, collectionID) {
		return pgx.ErrNoRows
	}
	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO collection_documents (collection_id, doc_id) VALUES ($1, $2)
		ON CONFLICT (collection_id, doc_id) DO NOTHING`,
		collectionID, docID,
	)
	if err != nil {
		return fmt.Errorf("collections: add document: %w", err)
	}
	return nil
}

// RemoveDocument removes docID from a collection the caller owns.
func (s *Service) RemoveDocument(ctx context.Context, orgID, userID, collectionID, docID string) error {
	if !s.owns(ctx, orgID, userID, collectionID) {
		return pgx.ErrNoRows
	}
	if _, err := s.pg.Pool.Exec(ctx, `
		DELETE FROM collection_documents WHERE collection_id = $1 AND doc_id = $2`,
		collectionID, docID,
	); err != nil {
		return fmt.Errorf("collections: remove document: %w", err)
	}
	return nil
}

// ListDocumentIDs returns the ids of every document in a collection the
// caller owns.
func (s *Service) ListDocumentIDs(ctx context.Context, orgID, userID, collectionID string) ([]string, error) {
	if !s.owns(ctx, orgID, userID, collectionID) {
		return nil, pgx.ErrNoRows
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT doc_id FROM collection_documents WHERE collection_id = $1 ORDER BY added_at DESC`,
		collectionID,
	)
	if err != nil {
		return nil, fmt.Errorf("collections: list documents: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) owns(ctx context.Context, orgID, userID, collectionID string) bool {
	var exists bool
	_ = s.pg.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM collections WHERE id = $1 AND org_id = $2 AND user_id = $3)`,
		collectionID, orgID, userID,
	).Scan(&exists)
	return exists
}
