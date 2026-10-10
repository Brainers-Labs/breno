package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/database/postgres/sql"
	appErrors "company-brain/api/internal/shared/errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type DocumentRepositoryImpl struct {
	client *Client
}

// The ingestion dedupe finds this by type assertion; fail the build, not
// dedupe, if the method ever drifts.
var _ repositories.DocumentHashLookup = (*DocumentRepositoryImpl)(nil)

func NewDocumentRepository(client *Client) repositories.DocumentRepository {
	return &DocumentRepositoryImpl{client: client}
}

// docScanTargets lists the destinations for the shared document column list
// (sql.Doc* SELECTs), so every read scans the same fields.
func docScanTargets(doc *entities.Document) []any {
	return []any{&doc.ID, &doc.OrgID, &doc.SourceID, &doc.Title, &doc.ContentHash, &doc.StoragePath, &doc.Status, &doc.CreatedAt, &doc.UpdatedAt, &doc.DeletedAt, &doc.SourceURL, &doc.CaptureMetadata, &doc.ThumbnailURL, &doc.Tags, &doc.Sensitivity,
		&doc.CreatedBy, &doc.Visibility, &doc.OriginalFilename, &doc.MimeType, &doc.SizeBytes, &doc.SourceType, &doc.SpaceID}
}

func (r *DocumentRepositoryImpl) Create(ctx context.Context, doc *entities.Document) error {
	doc.CreatedAt = time.Now()
	doc.UpdatedAt = time.Now()
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	if doc.Sensitivity == "" {
		doc.Sensitivity = "internal"
	}
	if doc.Visibility == "" {
		doc.Visibility = "workspace"
	}

	// Source provenance of a synced item (all NULL for anything else).
	var connID, provider, objType, extID, author any
	var srcCreated, srcUpdated any
	if p := doc.Provenance; p != nil && p.ConnectionID != "" && p.ExternalID != "" {
		connID, provider, objType, extID = p.ConnectionID, nonEmptyArg(p.Provider), nonEmptyArg(p.ObjectType), p.ExternalID
		author = nonEmptyArg(p.Author)
		if p.CreatedAt != nil {
			srcCreated = *p.CreatedAt
		}
		if p.UpdatedAt != nil {
			srcUpdated = *p.UpdatedAt
		}
	}

	err := r.client.Pool.QueryRow(ctx, sql.DocInsert,
		doc.ID, doc.OrgID, doc.SourceID, doc.Title, doc.ContentHash, doc.StoragePath, doc.Status, doc.CreatedAt, doc.UpdatedAt, doc.SourceURL, doc.CaptureMetadata, doc.ThumbnailURL, doc.Tags, doc.Sensitivity,
		doc.CreatedBy, doc.Visibility, doc.OriginalFilename, doc.MimeType, doc.SizeBytes, doc.SourceType,
		connID, provider, objType, extID, author, srcCreated, srcUpdated,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create document record: %w", err)
	}
	return nil
}

// nonEmptyArg is s as a nullable query argument ("" → NULL).
func nonEmptyArg(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *DocumentRepositoryImpl) GetByID(ctx context.Context, id string) (*entities.Document, error) {
	var doc entities.Document
	err := r.client.Pool.QueryRow(ctx, sql.DocGetByID, id).Scan(
		docScanTargets(&doc)...,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query document failed: %w", err)
	}
	return &doc, nil
}

func (r *DocumentRepositoryImpl) GetByIDForOrg(ctx context.Context, id string, orgID string) (*entities.Document, error) {
	var doc entities.Document
	err := r.client.Pool.QueryRow(ctx, sql.DocGetByIDForOrg, id, orgID).Scan(
		docScanTargets(&doc)...,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query document failed: %w", err)
	}
	return &doc, nil
}

// GetByHashForOrg finds orgID's live document with this content hash
// (repositories.DocumentHashLookup).
func (r *DocumentRepositoryImpl) GetByHashForOrg(ctx context.Context, hash string, orgID string) (*entities.Document, error) {
	var doc entities.Document
	err := r.client.Pool.QueryRow(ctx, sql.DocGetByHashForOrg, hash, orgID).Scan(
		docScanTargets(&doc)...,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query document hash failed: %w", err)
	}
	return &doc, nil
}

// GetBySourceURL reports absence as (nil, nil): a URL the org has never
// captured is the expected case on every new capture, not an error.
func (r *DocumentRepositoryImpl) GetBySourceURL(ctx context.Context, sourceURL string, orgID string) (*entities.Document, error) {
	var doc entities.Document
	err := r.client.Pool.QueryRow(ctx, sql.DocGetBySourceURL, sourceURL, orgID).Scan(
		docScanTargets(&doc)...,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("query document source_url failed: %w", err)
	}
	return &doc, nil
}

// DedupeCandidatesByHash implements repositories.DocumentDedupeCandidates.
func (r *DocumentRepositoryImpl) DedupeCandidatesByHash(ctx context.Context, hash string, orgID string) ([]*entities.Document, error) {
	return r.queryDocs(ctx, "query dedupe candidates by hash", sql.DocDedupeCandidatesByHash, hash, orgID)
}

// DedupeCandidatesByURL implements repositories.DocumentDedupeCandidates.
func (r *DocumentRepositoryImpl) DedupeCandidatesByURL(ctx context.Context, sourceURL string, orgID string) ([]*entities.Document, error) {
	return r.queryDocs(ctx, "query dedupe candidates by url", sql.DocDedupeCandidatesByURL, sourceURL, orgID)
}

func (r *DocumentRepositoryImpl) queryDocs(ctx context.Context, what, q string, args ...any) ([]*entities.Document, error) {
	rows, err := r.client.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("%s failed: %w", what, err)
	}
	defer rows.Close()
	var docs []*entities.Document
	for rows.Next() {
		var doc entities.Document
		if err := rows.Scan(docScanTargets(&doc)...); err != nil {
			return nil, fmt.Errorf("%s scan failed: %w", what, err)
		}
		docs = append(docs, &doc)
	}
	return docs, rows.Err()
}

func (r *DocumentRepositoryImpl) ListByOrg(ctx context.Context, orgID string) ([]*entities.Document, error) {
	rows, err := r.client.Pool.Query(ctx, sql.DocListByOrg, orgID)
	if err != nil {
		return nil, fmt.Errorf("query documents list failed: %w", err)
	}
	defer rows.Close()

	var documents []*entities.Document
	for rows.Next() {
		var doc entities.Document
		err := rows.Scan(
			docScanTargets(&doc)...,
		)
		if err != nil {
			return nil, err
		}
		documents = append(documents, &doc)
	}
	return documents, nil
}

// ListByOrgPage returns a bounded page of documents at the DB level (H4.3).
func (r *DocumentRepositoryImpl) ListByOrgPage(ctx context.Context, orgID string, limit, offset int) ([]*entities.Document, error) {
	rows, err := r.client.Pool.Query(ctx, sql.DocListByOrgPage, orgID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query documents page failed: %w", err)
	}
	defer rows.Close()

	var documents []*entities.Document
	for rows.Next() {
		var doc entities.Document
		if err := rows.Scan(
			docScanTargets(&doc)...,
		); err != nil {
			return nil, err
		}
		documents = append(documents, &doc)
	}
	return documents, nil
}

// ListByOrgPaginated implements cursor pagination stubs
func (r *DocumentRepositoryImpl) ListByOrgPaginated(ctx context.Context, orgID string, cursor string, limit int) ([]*entities.Document, string, error) {
	// Temporarily fallback to simple listing during Hackathon MVP phase
	docs, err := r.ListByOrg(ctx, orgID)
	if err != nil {
		return nil, "", err
	}

	// Stub return parameters for next cursor
	nextCursor := ""
	if len(docs) > 0 {
		nextCursor = docs[len(docs)-1].CreatedAt.Format(time.RFC3339)
	}

	return docs, nextCursor, nil
}

func (r *DocumentRepositoryImpl) Update(ctx context.Context, doc *entities.Document) error {
	doc.UpdatedAt = time.Now()
	cmdTag, err := r.client.Pool.Exec(ctx, sql.DocUpdate, doc.Title, doc.StoragePath, doc.Status, doc.UpdatedAt, doc.SourceURL, doc.CaptureMetadata, doc.ThumbnailURL, doc.ID)
	if err != nil {
		return fmt.Errorf("failed to update document record: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

// UpdateTags sets a document's tag list without touching its other fields —
// the card-detail "+" tag affordance edits tags far more often than anything
// else on a card, and shouldn't race a concurrent title/status update.
func (r *DocumentRepositoryImpl) UpdateTags(ctx context.Context, id string, orgID string, tags []string) error {
	if tags == nil {
		tags = []string{}
	}
	cmdTag, err := r.client.Pool.Exec(ctx, sql.DocUpdateTags, tags, time.Now(), id, orgID)
	if err != nil {
		return fmt.Errorf("failed to update document tags: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

func (r *DocumentRepositoryImpl) Delete(ctx context.Context, id string) error {
	deletedAt := time.Now()
	cmdTag, err := r.client.Pool.Exec(ctx, sql.DocDelete, deletedAt, id)
	if err != nil {
		return fmt.Errorf("failed to delete document record: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return appErrors.ErrNotFound
	}
	return nil
}

// CreateShare mints (or returns the existing) public share token for a
// document — mirrors the quiz package's CreateShare exactly.
func (r *DocumentRepositoryImpl) CreateShare(ctx context.Context, docID string) (string, error) {
	var existing string
	if err := r.client.Pool.QueryRow(ctx, sql.DocShareExisting, docID).Scan(&existing); err == nil {
		return existing, nil
	}

	token, err := randomShareToken()
	if err != nil {
		return "", err
	}
	if _, err := r.client.Pool.Exec(ctx, sql.DocShareInsert, token, docID); err != nil {
		return "", fmt.Errorf("could not create share link: %w", err)
	}
	return token, nil
}

// GetByShareToken resolves a public share token — no org scoping, this is
// the unauthenticated "Share" read path (same tradeoff as GetSharedQuiz).
func (r *DocumentRepositoryImpl) GetByShareToken(ctx context.Context, token string) (*entities.Document, error) {
	var doc entities.Document
	err := r.client.Pool.QueryRow(ctx, sql.DocGetByShareToken, token).Scan(
		docScanTargets(&doc)...,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appErrors.ErrNotFound
		}
		return nil, fmt.Errorf("query shared document failed: %w", err)
	}
	return &doc, nil
}

// canonicalPair orders two ids consistently so a link is always stored as
// exactly one row regardless of which document the caller started from.
func canonicalPair(a, b string) (string, string) {
	if a <= b {
		return a, b
	}
	return b, a
}

// CreateLink adds a manual link between two documents — idempotent, so
// linking the same pair twice is a no-op rather than a constraint error.
func (r *DocumentRepositoryImpl) CreateLink(ctx context.Context, orgID, createdBy, idA, idB string) error {
	a, b := canonicalPair(idA, idB)
	_, err := r.client.Pool.Exec(ctx, sql.DocLinkInsert, uuid.New().String(), orgID, a, b, createdBy)
	if err != nil {
		return fmt.Errorf("could not create document link: %w", err)
	}
	return nil
}

// DeleteLink removes a manual link between two documents, in either order.
func (r *DocumentRepositoryImpl) DeleteLink(ctx context.Context, orgID, idA, idB string) error {
	a, b := canonicalPair(idA, idB)
	if _, err := r.client.Pool.Exec(ctx, sql.DocLinkDelete, orgID, a, b); err != nil {
		return fmt.Errorf("could not delete document link: %w", err)
	}
	return nil
}

// LinkedDocumentIDs returns the ids of every document manually linked to docID.
func (r *DocumentRepositoryImpl) LinkedDocumentIDs(ctx context.Context, orgID, docID string) ([]string, error) {
	rows, err := r.client.Pool.Query(ctx, sql.DocLinkedIDs, docID, orgID)
	if err != nil {
		return nil, fmt.Errorf("could not list linked documents: %w", err)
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

func randomShareToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

var _ repositories.DocumentFilteredLister = (*DocumentRepositoryImpl)(nil)

// ListByOrgFiltered returns a bounded, filtered page of live documents,
// newest first. Filter values are always bound as parameters.
func (r *DocumentRepositoryImpl) ListByOrgFiltered(ctx context.Context, orgID string, f repositories.DocumentListFilter, limit, offset int) ([]*entities.Document, error) {
	where := []string{"org_id = $1", "deleted_at IS NULL"}
	args := []any{orgID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.SourceType != "" {
		add("source_type = $%d", f.SourceType)
	}
	if f.Status != "" {
		add("status = $%d", f.Status)
	}
	if f.SpaceID != "" {
		add("space_id::text = $%d", f.SpaceID)
	}
	if f.Tag != "" {
		add("$%d = ANY(tags)", f.Tag)
	}
	if f.CreatedBy != "" {
		add("created_by::text = $%d", f.CreatedBy)
	}
	if f.Query != "" {
		add("title ILIKE '%%' || $%d || '%%'", escapeLike(f.Query))
	}
	if f.UpdatedSince != nil {
		add("updated_at >= $%d", *f.UpdatedSince)
	}
	args = append(args, limit, offset)
	q := `SELECT id, org_id, source_id, title, content_hash, storage_path, status, created_at, updated_at, deleted_at, source_url, capture_metadata, thumbnail_url, tags, COALESCE(sensitivity,'internal'), created_by::text, visibility, original_filename, mime_type, size_bytes, source_type, space_id::text
		FROM documents WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := r.client.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query filtered documents failed: %w", err)
	}
	defer rows.Close()
	var documents []*entities.Document
	for rows.Next() {
		var doc entities.Document
		if err := rows.Scan(docScanTargets(&doc)...); err != nil {
			return nil, err
		}
		documents = append(documents, &doc)
	}
	return documents, rows.Err()
}

// escapeLike escapes LIKE wildcards so a title search is a plain substring.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
