package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/postgres/sql"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/jackc/pgx/v5"
)

type EvidenceRepositoryImpl struct {
	client *Client
}

func NewEvidenceRepository(client *Client) repositories.EvidenceRepository {
	return &EvidenceRepositoryImpl{client: client}
}

func (r *EvidenceRepositoryImpl) Create(ctx context.Context, ev *entities.Evidence) error {
	ev.CreatedAt = time.Now()
	ev.UpdatedAt = time.Now()

	err := r.client.Pool.QueryRow(ctx, sql.EvidenceInsert,
		ev.ID, ev.DocID, ev.ExtractedText, ev.ConfidenceScore, ev.Metadata, ev.CreatedAt, ev.UpdatedAt,
	).Scan(&ev.ID, &ev.CreatedAt, &ev.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create evidence record: %w", err)
	}
	return nil
}

func (r *EvidenceRepositoryImpl) GetByID(ctx context.Context, id string) (*entities.Evidence, error) {
	var ev entities.Evidence
	err := r.client.Pool.QueryRow(ctx, sql.EvidenceGetByID, id).Scan(
		&ev.ID, &ev.DocID, &ev.ExtractedText, &ev.ConfidenceScore, &ev.Metadata, &ev.CreatedAt, &ev.UpdatedAt, &ev.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query evidence failed: %w", err)
	}
	return &ev, nil
}

func (r *EvidenceRepositoryImpl) ListByDocument(ctx context.Context, docID string) ([]*entities.Evidence, error) {
	rows, err := r.client.Pool.Query(ctx, sql.EvidenceListByDoc, docID)
	if err != nil {
		return nil, fmt.Errorf("query evidence list failed: %w", err)
	}
	defer rows.Close()

	var evidenceList []*entities.Evidence
	for rows.Next() {
		var ev entities.Evidence
		err := rows.Scan(
			&ev.ID, &ev.DocID, &ev.ExtractedText, &ev.ConfidenceScore, &ev.Metadata, &ev.CreatedAt, &ev.UpdatedAt, &ev.DeletedAt,
		)
		if err != nil {
			return nil, err
		}
		evidenceList = append(evidenceList, &ev)
	}
	return evidenceList, nil
}

func (r *EvidenceRepositoryImpl) Delete(ctx context.Context, id string) error {
	deletedAt := time.Now()
	cmdTag, err := r.client.Pool.Exec(ctx, sql.EvidenceDelete, deletedAt, id)
	if err != nil {
		return fmt.Errorf("failed to delete evidence record: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *EvidenceRepositoryImpl) GetContentByDocument(ctx context.Context, docID string) (string, *string, error) {
	var extractedText string
	var contentJSON *string
	err := r.client.Pool.QueryRow(ctx, sql.EvidenceGetContentByDoc, docID).Scan(&extractedText, &contentJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, appErrors.ErrNotFound
		}
		return "", nil, fmt.Errorf("query evidence content failed: %w", err)
	}
	return extractedText, contentJSON, nil
}

func (r *EvidenceRepositoryImpl) UpdateContent(ctx context.Context, docID string, extractedText string, contentJSON string) error {
	var id string
	err := r.client.Pool.QueryRow(ctx, sql.EvidenceUpdateContent, docID, extractedText, contentJSON).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return appErrors.ErrNotFound
		}
		return fmt.Errorf("failed to update evidence content: %w", err)
	}
	return nil
}

func (r *EvidenceRepositoryImpl) WordCountsForDocs(ctx context.Context, docIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(docIDs))
	if len(docIDs) == 0 {
		return out, nil
	}

	rows, err := r.client.Pool.Query(ctx, sql.EvidenceWordCountsForDocs, docIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch word counts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var docID string
		var words int
		if err := rows.Scan(&docID, &words); err != nil {
			return nil, fmt.Errorf("failed to scan word count: %w", err)
		}
		out[docID] = words
	}
	return out, rows.Err()
}
