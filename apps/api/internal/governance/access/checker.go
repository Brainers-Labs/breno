package access

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	search "company-brain/api/internal/domain/search"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Querier is the slice of pgxpool.Pool the checker needs.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Checker evaluates DocReadPredicate for seams that cannot embed it in their
// own SQL (graph triples, memory records, export id lists).
type Checker struct {
	db Querier
}

func NewChecker(db Querier) *Checker { return &Checker{db: db} }

// uuidStrings keeps only well-formed ids (a malformed id would fail the
// ::uuid[] cast and sink the whole batch).
func uuidStrings(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := uuid.Parse(id); err == nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ReadableDocs returns the subset of docIDs (live, in caller.OrgID) the caller may read.
func (c *Checker) ReadableDocs(ctx context.Context, caller Caller, docIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	ids := uuidStrings(docIDs)
	if len(ids) == 0 {
		return out, nil
	}
	q := `SELECT d.id::text FROM documents d
		WHERE d.id = ANY($1::uuid[]) AND d.org_id = $2::uuid AND d.deleted_at IS NULL
		  AND ` + DocReadPredicate("d", 3, 4)
	rows, err := c.db.Query(ctx, q, ids, caller.OrgID, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("access: readable docs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ReadableEvidence maps each evidence id whose document the caller may read
// to that document id. Unknown, unreadable or filtered-out evidence is absent.
// Filters are applied here rather than by the caller because the document is
// the only thing a filter can be evaluated against — a graph triple carries an
// entity name and an evidence id, nothing else.
func (c *Checker) ReadableEvidence(ctx context.Context, caller Caller, evidenceIDs []string, filters *search.Filters) (map[string]string, error) {
	out := map[string]string{}
	ids := uuidStrings(evidenceIDs)
	if len(ids) == 0 {
		return out, nil
	}
	filterClause, filterArgs, _ := filters.SQLClause("d", 5)
	q := `SELECT e.id::text, d.id::text FROM evidence e
		JOIN documents d ON d.id = e.doc_id
		WHERE e.id = ANY($1::uuid[]) AND d.org_id = $2::uuid AND d.deleted_at IS NULL
		  AND ` + DocReadPredicate("d", 3, 4) + filterClause
	args := []any{ids, caller.OrgID, caller.UserArg(), caller.RolesArg()}
	args = append(args, filterArgs...)
	rows, err := c.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("access: readable evidence: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ev, doc string
		if err := rows.Scan(&ev, &doc); err != nil {
			return nil, err
		}
		out[ev] = doc
	}
	return out, rows.Err()
}

// UnreadableDocs returns the ids among refs that are documents of the org the
// caller may NOT read (deleted documents count as unreadable). Ids that are
// not documents at all are absent — refs may also name meetings etc.
func (c *Checker) UnreadableDocs(ctx context.Context, caller Caller, refs []string) (map[string]bool, error) {
	out := map[string]bool{}
	ids := uuidStrings(refs)
	if len(ids) == 0 {
		return out, nil
	}
	q := `SELECT d.id::text FROM documents d
		WHERE d.id = ANY($1::uuid[]) AND d.org_id = $2::uuid
		  AND (d.deleted_at IS NOT NULL OR NOT ` + DocReadPredicate("d", 3, 4) + `)`
	rows, err := c.db.Query(ctx, q, ids, caller.OrgID, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("access: unreadable docs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// AllowedSensitivities returns the labels the caller may read (public and
// internal always) — the same grants SensitivityPredicate consults.
func (c *Checker) AllowedSensitivities(ctx context.Context, caller Caller) (map[string]bool, error) {
	out := map[string]bool{"public": true, "internal": true}
	if caller.OrgID == "" {
		return out, nil
	}
	rows, err := c.db.Query(ctx, `
		SELECT DISTINCT kl.sensitivity FROM label_grants lg
		JOIN knowledge_labels kl ON kl.id = lg.label_id
		WHERE lg.workspace_id = $1::uuid
		  AND (lg.user_id = $2::uuid OR lg.role_id = ANY($3::uuid[]))`,
		caller.OrgID, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("access: allowed sensitivities: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// ResolveRoles derives the caller's RBAC role ids from their membership in
// orgID — for entry points (MCP tokens) whose identity carries no roles.
func (c *Checker) ResolveRoles(ctx context.Context, orgID, userID uuid.UUID) ([]uuid.UUID, error) {
	var role *string
	var superAdmin bool
	err := c.db.QueryRow(ctx, `
		SELECT (SELECT role FROM organization_members
		         WHERE org_id = $1 AND user_id = $2 AND deleted_at IS NULL),
		       EXISTS (SELECT 1 FROM user_roles WHERE user_id = $2 AND role_id = $3)`,
		orgID, userID, SuperAdminRoleID).Scan(&role, &superAdmin)
	if err != nil {
		return nil, fmt.Errorf("access: resolve roles: %w", err)
	}
	r := ""
	if role != nil {
		r = *role
	}
	return MembershipRoleIDs(r, superAdmin), nil
}

// MemoryDocRefs lists the document ids a memory record was derived from:
// "doc:<id>" mirrors, provenance document, and uuid-shaped evidence refs.
func MemoryDocRefs(r *memDomain.MemoryRecord) []string {
	var refs []string
	if strings.HasPrefix(r.Key, "doc:") {
		refs = append(refs, strings.TrimPrefix(r.Key, "doc:"))
	}
	if r.Provenance.DocumentID != "" {
		refs = append(refs, r.Provenance.DocumentID)
	}
	refs = append(refs, r.Provenance.EvidenceRefs...)
	var v struct {
		DocID string `json:"doc_id"`
	}
	if len(r.Value) > 0 && json.Unmarshal(r.Value, &v) == nil && v.DocID != "" {
		refs = append(refs, v.DocID)
	}
	return refs
}

// FilterMemory drops records the caller may not see: private memories of
// someone else, sensitivities without a grant, and records derived from a
// document the caller cannot read. Errors fail closed (nil, err).
func (c *Checker) FilterMemory(ctx context.Context, caller Caller, recs []*memDomain.MemoryRecord) ([]*memDomain.MemoryRecord, error) {
	if len(recs) == 0 {
		return recs, nil
	}
	allowed, err := c.AllowedSensitivities(ctx, caller)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, r := range recs {
		refs = append(refs, MemoryDocRefs(r)...)
	}
	denied, err := c.UnreadableDocs(ctx, caller, refs)
	if err != nil {
		return nil, err
	}
	viewer, _ := uuid.Parse(caller.UserID)
	out := make([]*memDomain.MemoryRecord, 0, len(recs))
	for _, r := range recs {
		if !r.VisibleTo(viewer) {
			continue
		}
		sens := r.Sensitivity
		if sens == "" {
			sens = "internal"
		}
		if !allowed[sens] {
			continue
		}
		blocked := false
		for _, ref := range MemoryDocRefs(r) {
			if denied[ref] {
				blocked = true
				break
			}
		}
		if !blocked {
			out = append(out, r)
		}
	}
	return out, nil
}

// FilterDecisions drops decisions supported by a document the caller cannot read.
func (c *Checker) FilterDecisions(ctx context.Context, caller Caller, ds []*memDomain.DecisionMemory) ([]*memDomain.DecisionMemory, error) {
	if len(ds) == 0 {
		return ds, nil
	}
	refsOf := func(d *memDomain.DecisionMemory) []string {
		refs := append([]string{}, d.EvidenceRefs...)
		if d.SourceID != "" {
			refs = append(refs, d.SourceID)
		}
		return refs
	}
	var all []string
	for _, d := range ds {
		all = append(all, refsOf(d)...)
	}
	denied, err := c.UnreadableDocs(ctx, caller, all)
	if err != nil {
		return nil, err
	}
	out := make([]*memDomain.DecisionMemory, 0, len(ds))
	for _, d := range ds {
		ok := true
		for _, ref := range refsOf(d) {
			if denied[ref] {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, d)
		}
	}
	return out, nil
}
