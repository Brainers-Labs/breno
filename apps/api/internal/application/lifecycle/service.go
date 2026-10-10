// Package lifecycle is the knowledge item lifecycle (M2): metadata changes
// (rename, sensitivity, visibility), trash → restore → purge, and note
// versions.
//
//   - Delete moves an item to the trash (documents.deleted_at). Every read
//     seam filters deleted_at, so a trashed item leaves search, answers,
//     graph context and memory recall at once (access.Checker treats deleted
//     documents as unreadable).
//   - A trashed item can be restored for RetentionDays by anyone who could
//     delete it (spaces.WriteRule).
//   - A trashed item can also be deleted for good right away (PurgeNow), by
//     its owner or a workspace admin. It is the same purge the sweep runs —
//     nothing is kept back — just asked for rather than waited for, and like
//     the sweep it refuses to touch a workspace under legal hold.
//   - After RetentionDays the hygiene sweep purges it — unless the workspace
//     is under legal hold — removing the row and everything derived from it:
//     evidence, chunks and embeddings, entity mentions and relationships,
//     canonical entities known only from it, decisions supported only by it,
//     memory mirrors, versions, jobs, its stored file and its Neo4j nodes.
//   - Editing a note keeps the previous text as a version; restoring a
//     version re-indexes the note fully.
package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/httpx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RetentionDays is how long a trashed item stays restorable.
const RetentionDays = 30

var (
	// ErrNotFound: no such (live or trashed, as asked) document in the org.
	ErrNotFound = errors.New("lifecycle: document not found")
	// ErrRestoreWindowPassed: the item was trashed more than RetentionDays ago.
	ErrRestoreWindowPassed = errors.New("lifecycle: the restore window has passed")
	// ErrVersionNotFound: no such version of the document.
	ErrVersionNotFound = errors.New("lifecycle: version not found")
	// ErrLegalHold: the workspace is under legal hold, so nothing tied to a
	// trashed item may be destroyed — not by the retention sweep and not by
	// someone asking for it now.
	ErrLegalHold = errors.New("lifecycle: the workspace is under legal hold")
)

// GraphPurger removes a document's projection from the graph store.
type GraphPurger interface {
	PurgeDocument(ctx context.Context, docID string) error
}

// FileStore deletes a stored original file.
type FileStore interface {
	Delete(ctx context.Context, path string) error
}

// Service implements the lifecycle against Postgres.
type Service struct {
	pg    *postgres.Client
	graph GraphPurger
	files FileStore
	audit *httpx.Audit
	log   *slog.Logger
	now   func() time.Time
}

func NewService(pg *postgres.Client, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{pg: pg, audit: httpx.NewAudit(pg.Pool), log: log, now: time.Now}
}

// SetGraphPurger enables removing purged documents from Neo4j.
func (s *Service) SetGraphPurger(g GraphPurger) { s.graph = g }

// SetFileStore enables deleting purged documents' stored files.
func (s *Service) SetFileStore(f FileStore) { s.files = f }

/* ------------------------------------------------------------------ owners */

// Owner is who added an item.
type Owner struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Owners resolves user ids to display names (name, else email).
func (s *Service) Owners(ctx context.Context, userIDs []string) (map[string]Owner, error) {
	out := map[string]Owner{}
	ids := validIDs(userIDs)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id::text, COALESCE(NULLIF(name, ''), email, '') FROM users WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: owners: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out[o.ID] = o
	}
	return out, rows.Err()
}

func validIDs(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if u, err := uuid.Parse(id); err == nil && u != uuid.Nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

/* ---------------------------------------------------------------- metadata */

// MetaUpdate is a PATCH /documents/{id}: nil fields are left alone.
type MetaUpdate struct {
	Title       *string
	Sensitivity *string
	Visibility  *string
}

// UpdateMeta applies a metadata change to a live document. Permission and
// validation are the caller's job (the HTTP handler); a sensitivity change
// is mirrored onto the document's entity mentions.
func (s *Service) UpdateMeta(ctx context.Context, orgID, docID, actorID string, u MetaUpdate) error {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE documents SET
		  title       = COALESCE($3, title),
		  sensitivity = COALESCE($4, sensitivity),
		  visibility  = COALESCE($5, visibility),
		  updated_at  = now()
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		docID, orgID, u.Title, u.Sensitivity, u.Visibility)
	if err != nil {
		return fmt.Errorf("lifecycle: update document: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if u.Sensitivity != nil {
		if _, err := tx.Exec(ctx, `UPDATE ai_entities SET sensitivity = $2 WHERE doc_id = $1`, docID, *u.Sensitivity); err != nil {
			return fmt.Errorf("lifecycle: mirror sensitivity: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	details := map[string]any{}
	if u.Title != nil {
		details["title"] = *u.Title
	}
	if u.Sensitivity != nil {
		details["sensitivity"] = *u.Sensitivity
	}
	if u.Visibility != nil {
		details["visibility"] = *u.Visibility
	}
	s.auditWrite(ctx, orgID, actorID, "document.updated", docID, details)
	return nil
}

/* ------------------------------------------------------------------- trash */

// Trash moves a live document to the trash.
func (s *Service) Trash(ctx context.Context, orgID, docID, actorID string) error {
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET deleted_at = now(), deleted_by = $3::uuid
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		docID, orgID, nullableUUID(actorID))
	if err != nil {
		return fmt.Errorf("lifecycle: trash: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.auditWrite(ctx, orgID, actorID, "document.trashed", docID, nil)
	return nil
}

// TrashItem is one trashed document as the trash list shows it.
type TrashItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	SourceType  string `json:"source_type,omitempty"`
	Visibility  string `json:"visibility"`
	Sensitivity string `json:"sensitivity"`
	SpaceID     string `json:"space_id,omitempty"`
	CreatedBy   string `json:"-"`
	DeletedByID string `json:"-"`
	Owner       *Owner `json:"owner,omitempty"`
	DeletedBy   *Owner `json:"deleted_by,omitempty"`
	// DeletionReason says why an item no person trashed is here:
	// "source_deleted" (deleted at its source) or "connection_removed".
	DeletionReason string    `json:"deletion_reason,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	DeletedAt      time.Time `json:"deleted_at"`
	// PurgeAfter is when the item is permanently deleted.
	PurgeAfter time.Time `json:"purge_after"`
	// CanRestore is whether the caller may restore it (the delete rule).
	CanRestore bool `json:"can_restore"`
}

// ListTrash returns trashed documents still inside the restore window that
// readPredicate (access.DocReadPredicate over alias d, user $2, roles $3)
// admits, newest first.
func (s *Service) ListTrash(ctx context.Context, orgID, readPredicate string, user string, roles []string, limit, offset int) ([]*TrashItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q := `
		SELECT d.id::text, d.title, COALESCE(d.source_type, ''), d.visibility, COALESCE(d.sensitivity, 'internal'),
		       COALESCE(d.space_id::text, ''), COALESCE(d.created_by::text, ''), COALESCE(d.deleted_by::text, ''),
		       COALESCE(d.deletion_reason, ''), d.created_at, d.deleted_at
		FROM documents d
		WHERE d.org_id = $1 AND d.deleted_at IS NOT NULL
		  AND d.deleted_at > now() - make_interval(days => $4)
		  AND ` + readPredicate + `
		ORDER BY d.deleted_at DESC
		LIMIT $5 OFFSET $6`
	rows, err := s.pg.Pool.Query(ctx, q, orgID, user, roles, RetentionDays, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: list trash: %w", err)
	}
	defer rows.Close()
	out := []*TrashItem{}
	for rows.Next() {
		var it TrashItem
		if err := rows.Scan(&it.ID, &it.Title, &it.SourceType, &it.Visibility, &it.Sensitivity, &it.SpaceID,
			&it.CreatedBy, &it.DeletedByID, &it.DeletionReason, &it.CreatedAt, &it.DeletedAt); err != nil {
			return nil, err
		}
		it.PurgeAfter = it.DeletedAt.Add(RetentionDays * 24 * time.Hour)
		out = append(out, &it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []string
	for _, it := range out {
		ids = append(ids, it.CreatedBy, it.DeletedByID)
	}
	owners, err := s.Owners(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, it := range out {
		if o, ok := owners[it.CreatedBy]; ok {
			it.Owner = &o
		}
		if o, ok := owners[it.DeletedByID]; ok {
			it.DeletedBy = &o
		}
	}
	return out, nil
}

// TrashedSensitivity is a trashed document's sensitivity label.
func (s *Service) TrashedSensitivity(ctx context.Context, orgID, docID string) (string, error) {
	var sens string
	err := s.pg.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(sensitivity, ''), 'internal') FROM documents
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NOT NULL`, docID, orgID).Scan(&sens)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return sens, err
}

// Restore brings a trashed document back, inside the restore window.
func (s *Service) Restore(ctx context.Context, orgID, docID, actorID string) error {
	var deletedAt time.Time
	err := s.pg.Pool.QueryRow(ctx, `SELECT deleted_at FROM documents WHERE id = $1 AND org_id = $2 AND deleted_at IS NOT NULL`,
		docID, orgID).Scan(&deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lifecycle: restore lookup: %w", err)
	}
	if s.now().Sub(deletedAt) > RetentionDays*24*time.Hour {
		return ErrRestoreWindowPassed
	}
	// A synced item restored after the sync trashed it (deleted at the
	// source, or its connection removed) is kept as owned knowledge: it is
	// detached from its source so the next sync doesn't trash it again.
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE documents SET deleted_at = NULL, deleted_by = NULL, updated_at = now(),
		  sync_state = CASE WHEN deletion_reason IS NOT NULL AND connection_id IS NOT NULL THEN 'detached' ELSE sync_state END,
		  deletion_reason = NULL
		WHERE id = $1 AND org_id = $2 AND deleted_at IS NOT NULL`, docID, orgID)
	if err != nil {
		return fmt.Errorf("lifecycle: restore: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.auditWrite(ctx, orgID, actorID, "document.restored", docID, nil)
	return nil
}

/* ------------------------------------------------------------------- purge */

// PurgeReport is one org's purge pass.
type PurgeReport struct {
	Purged        int  `json:"purged"`
	SkippedByHold bool `json:"skipped_legal_hold"`
	Failed        int  `json:"failed"`
}

// LegalHold reports whether the workspace is under legal hold.
func (s *Service) LegalHold(ctx context.Context, orgID string) (bool, error) {
	var hold bool
	err := s.pg.Pool.QueryRow(ctx, `SELECT legal_hold FROM organizations WHERE id = $1`, orgID).Scan(&hold)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return hold, err
}

// PurgeExpired permanently deletes orgID's documents trashed more than
// RetentionDays ago — nothing while the workspace is under legal hold.
func (s *Service) PurgeExpired(ctx context.Context, orgID string) (*PurgeReport, error) {
	org, err := uuid.Parse(orgID)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: bad org id: %w", err)
	}
	ctx = postgres.ScopeToOrg(ctx, org)
	rep := &PurgeReport{}
	hold, err := s.LegalHold(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: legal hold: %w", err)
	}
	if hold {
		rep.SkippedByHold = true
		return rep, nil
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id::text FROM documents
		WHERE org_id = $1 AND deleted_at IS NOT NULL AND deleted_at < $2
		ORDER BY deleted_at LIMIT 500`, orgID, s.now().Add(-RetentionDays*24*time.Hour))
	if err != nil {
		return nil, fmt.Errorf("lifecycle: list expired: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if err := s.purge(ctx, orgID, id, "", true); err != nil {
			if errors.Is(err, ErrNotFound) {
				continue // restored or purged by another replica meanwhile
			}
			rep.Failed++
			s.log.Error("lifecycle: purge failed", "org_id", orgID, "doc_id", id, "error", err)
			continue
		}
		rep.Purged++
	}
	return rep, nil
}

// PurgeNow permanently deletes a trashed item immediately — the same purge the
// retention sweep runs, asked for rather than waited for.
//
// It refuses a workspace under legal hold (ErrLegalHold): an item whose
// retention is a compliance obligation cannot be destroyed early by anyone,
// which is the whole point of the hold. The item must be in the trash, so this
// is never a way to skip the trash on a live document — the caller deletes it
// first (Trash), which is what every read seam and the audit trail already
// know how to describe.
//
// Permission (the item's owner, or a workspace admin) is the HTTP layer's job,
// as it is for restore: this is the operation, not the rule about who may ask.
func (s *Service) PurgeNow(ctx context.Context, orgID, docID, actorID string) error {
	org, err := uuid.Parse(orgID)
	if err != nil {
		return fmt.Errorf("lifecycle: bad org id: %w", err)
	}
	ctx = postgres.ScopeToOrg(ctx, org)
	hold, err := s.LegalHold(ctx, orgID)
	if err != nil {
		return fmt.Errorf("lifecycle: legal hold: %w", err)
	}
	if hold {
		return ErrLegalHold
	}
	return s.purge(ctx, orgID, docID, actorID, true)
}

// PurgePrivateItems hard-deletes every private item a person owns in a
// workspace — trashed or not, because nothing is being kept for them — and
// everything derived from it. It is what a departing account takes with it:
// items shared with the workspace stay, so the workspace keeps its knowledge.
//
// The caller (workspacesecurity, on DELETE /me) runs this per workspace,
// before the account is anonymised, so the item purge still has an owner to
// match on.
func (s *Service) PurgePrivateItems(ctx context.Context, orgID, userID string) (int, error) {
	org, err := uuid.Parse(orgID)
	if err != nil {
		return 0, fmt.Errorf("lifecycle: bad org id: %w", err)
	}
	ctx = postgres.ScopeToOrg(ctx, org)
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id::text FROM documents
		WHERE org_id = $1 AND created_by = $2 AND visibility = 'private'
		ORDER BY created_at`, orgID, userID)
	if err != nil {
		return 0, fmt.Errorf("lifecycle: list private items: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	purged := 0
	for _, id := range ids {
		if err := s.purge(ctx, orgID, id, "", false); err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return purged, fmt.Errorf("lifecycle: purge private item %s: %w", id, err)
		}
		purged++
	}
	return purged, nil
}

// purge hard-deletes one of a workspace's documents and everything derived
// from it. requireTrashed is the difference between the retention sweep (and
// the immediate delete), which only ever touch what someone threw away, and an
// account deletion, which takes a person's private items whether they were in
// the trash or not.
//
// actorID is who asked, when a person did (the immediate delete). The sweeps
// pass "" — nobody asked, the schedule did.
func (s *Service) purge(ctx context.Context, orgID, docID, actorID string, requireTrashed bool) error {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var storagePath string
	err = tx.QueryRow(ctx, `SELECT COALESCE(storage_path, '') FROM documents
		WHERE id = $1 AND org_id = $2 AND (NOT $3 OR deleted_at IS NOT NULL) FOR UPDATE`, docID, orgID, requireTrashed).Scan(&storagePath)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	// Canonical identities this document mentioned: candidates for removal
	// once its mentions are gone.
	var canonicals []string
	crow, err := tx.Query(ctx, `SELECT DISTINCT canonical_id::text FROM ai_entities WHERE doc_id = $1 AND canonical_id IS NOT NULL`, docID)
	if err != nil {
		return err
	}
	for crow.Next() {
		var c string
		if crow.Scan(&c) == nil {
			canonicals = append(canonicals, c)
		}
	}
	crow.Close()

	steps := []struct {
		name string
		sql  string
	}{
		// Memory mirrors and records derived from the document.
		{"memory", `DELETE FROM memory_records WHERE org_id = $2 AND (key = 'doc:' || $1::text
			OR provenance->>'document_id' = $1::text OR value->>'doc_id' = $1::text)`},
		// Decisions supported only by this document go; others lose the ref.
		{"decisions only from it", `DELETE FROM decision_memory WHERE org_id = $2
			AND (source_id = $1::text
			     OR (evidence_refs @> to_jsonb(ARRAY[$1::text]) AND jsonb_array_length(evidence_refs) = 1))`},
		{"decision refs", `UPDATE decision_memory SET evidence_refs = evidence_refs - $1::text
			WHERE org_id = $2 AND evidence_refs ? $1::text`},
		// Text-keyed provenance rows (no FKs).
		{"search provenance", `DELETE FROM search_provenance WHERE document_id = $1::text`},
		{"evidence links", `DELETE FROM evidence_links WHERE evidence_id IN (SELECT id FROM evidence WHERE doc_id = $1::uuid)`},
		{"shares", `DELETE FROM knowledge_shares WHERE org_id = $2 AND object_type = 'document' AND object_id = $1`},
		{"meeting link", `UPDATE meetings SET document_id = NULL WHERE org_id = $2 AND document_id = $1`},
		// The document: cascades to evidence → chunks/embeddings, processing
		// jobs, entity mentions, relationships, analysis, quizzes, shares,
		// links, collection entries and versions.
		{"document", `DELETE FROM documents WHERE id = $1 AND org_id = $2`},
	}
	for _, st := range steps {
		args := []any{docID}
		if strings.Contains(st.sql, "$2") {
			args = append(args, orgID)
		}
		if _, err := tx.Exec(ctx, st.sql, args...); err != nil {
			return fmt.Errorf("purge %s: %w", st.name, err)
		}
	}
	if len(canonicals) > 0 {
		// Identities known only from this document (no remaining mentions,
		// nothing merged into them).
		if _, err := tx.Exec(ctx, `
			DELETE FROM canonical_entities c
			WHERE c.org_id = $1 AND c.id = ANY($2::uuid[])
			  AND NOT EXISTS (SELECT 1 FROM ai_entities m WHERE m.canonical_id = c.id)
			  AND NOT EXISTS (SELECT 1 FROM canonical_entities mc WHERE mc.merged_into = c.id)`,
			orgID, canonicals); err != nil {
			return fmt.Errorf("purge canonical entities: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Outside the database: best effort, logged — the row is gone either way.
	if s.graph != nil {
		if err := s.graph.PurgeDocument(ctx, docID); err != nil {
			s.log.Warn("lifecycle: purged document still in the graph store (Neo4j unavailable?) — remove it by re-running the purge projection",
				"doc_id", docID, "org_id", orgID, "error", err)
		}
	} else {
		s.log.Warn("lifecycle: no graph store configured; Neo4j nodes for the purged document were not removed", "doc_id", docID)
	}
	if storagePath != "" && s.files != nil {
		if err := s.files.Delete(ctx, storagePath); err != nil {
			s.log.Warn("lifecycle: purged document's stored file could not be deleted", "doc_id", docID, "path", storagePath, "error", err)
		}
	}
	details := map[string]any{"file_deleted": storagePath != "" && s.files != nil}
	if actorID != "" {
		// A person asked for this one, and the audit trail should say so: the
		// sweeps' rows have no actor, and "gone, on request" is the record a
		// permanent delete owes.
		details["immediate"] = true
	}
	s.auditWrite(ctx, orgID, actorID, "document.purged", docID, details)
	return nil
}

/* ---------------------------------------------------------------- versions */

// Version is one earlier text of a note.
type Version struct {
	Version     int             `json:"version"`
	Text        string          `json:"text"`
	ContentJSON json.RawMessage `json:"content_json,omitempty"`
	EditedByID  string          `json:"-"`
	EditedBy    *Owner          `json:"edited_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// SaveVersion records text as the document's next version (the text it had
// before an edit). contentJSON may be "" (none).
func (s *Service) SaveVersion(ctx context.Context, orgID, docID, editorID, text, contentJSON string) (int, error) {
	var cj any
	if strings.TrimSpace(contentJSON) != "" && contentJSON != "null" {
		cj = contentJSON
	}
	var v int
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO document_versions (org_id, doc_id, version, text, content_json, edited_by)
		VALUES ($1, $2,
		        COALESCE((SELECT max(version) FROM document_versions WHERE doc_id = $2), 0) + 1,
		        $3, $4::jsonb, $5::uuid)
		RETURNING version`, orgID, docID, text, cj, nullableUUID(editorID)).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("lifecycle: save version: %w", err)
	}
	return v, nil
}

// ListVersions returns a document's versions, newest first.
func (s *Service) ListVersions(ctx context.Context, orgID, docID string) ([]*Version, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT version, text, content_json::text, COALESCE(edited_by::text, ''), created_at
		FROM document_versions WHERE org_id = $1 AND doc_id = $2
		ORDER BY version DESC`, orgID, docID)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: list versions: %w", err)
	}
	defer rows.Close()
	out := []*Version{}
	var editors []string
	for rows.Next() {
		var v Version
		var cj *string
		if err := rows.Scan(&v.Version, &v.Text, &cj, &v.EditedByID, &v.CreatedAt); err != nil {
			return nil, err
		}
		if cj != nil {
			v.ContentJSON = json.RawMessage(*cj)
		}
		editors = append(editors, v.EditedByID)
		out = append(out, &v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	owners, err := s.Owners(ctx, editors)
	if err != nil {
		return nil, err
	}
	for _, v := range out {
		if o, ok := owners[v.EditedByID]; ok {
			v.EditedBy = &o
		}
	}
	return out, nil
}

// GetVersion returns one version.
func (s *Service) GetVersion(ctx context.Context, orgID, docID string, version int) (*Version, error) {
	var v Version
	var cj *string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT version, text, content_json::text, COALESCE(edited_by::text, ''), created_at
		FROM document_versions WHERE org_id = $1 AND doc_id = $2 AND version = $3`,
		orgID, docID, version).Scan(&v.Version, &v.Text, &cj, &v.EditedByID, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}
	if cj != nil {
		v.ContentJSON = json.RawMessage(*cj)
	}
	return &v, nil
}

/* ------------------------------------------------------------------- audit */

func (s *Service) auditWrite(ctx context.Context, orgID, actorID, action, docID string, details map[string]any) {
	org, err := uuid.Parse(orgID)
	if err != nil {
		return
	}
	actor, _ := uuid.Parse(actorID)
	s.audit.Write(ctx, org, actor, action, "document", docID, details)
}

func nullableUUID(id string) any {
	if u, err := uuid.Parse(id); err == nil && u != uuid.Nil {
		return u
	}
	return nil
}
