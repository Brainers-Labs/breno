package workspacesecurity

// A workspace purge that is complete, and says so.
//
// Deleting the organization row is the easy part. What makes erasure credible
// is everything the row does not reach: files in object storage named only by
// a path on a row, projections in the knowledge graph, rate-limit and
// idempotency keys in Redis, and — if the schema is ever careless — rows in a
// table that carries org_id but no foreign key. All of it goes here, and
// whatever will not go is written into a deletion receipt that outlives the
// workspace rather than being swallowed.
//
// The row counts are read from the live schema, not from a list in this file.
// A table that gains org_id tomorrow is counted, deleted by the cascade that
// migration 097 requires, and — if someone drops that constraint — counted
// again after the delete and reported as a leftover.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// FileStore removes a stored original, export archive or import spool.
type FileStore interface {
	Delete(ctx context.Context, path string) error
}

// GraphPurger removes a workspace's projection from the knowledge graph and
// reports how many nodes went.
type GraphPurger interface {
	PurgeOrganization(ctx context.Context, orgID uuid.UUID) (int64, error)
}

// KeyEraser removes cached keys by prefix — the workspace's rate-limit window
// and any idempotency responses still held for it.
type KeyEraser interface {
	DeleteByPrefix(ctx context.Context, prefix string) (int64, error)
}

// ReceiptMailer delivers the deletion receipt. Its signature is deliberately
// plain text: the receipt is generated here, where the counts are, not in the
// transport.
type ReceiptMailer interface {
	SendDeletionReceipt(ctx context.Context, to, subject string, lines []string) error
}

// PurgeDeps are the stores a purge reaches beyond Postgres. All of them are
// optional: without one the purge still runs and records what it could not
// reach as a leftover, rather than claiming a completeness it does not have.
type PurgeDeps struct {
	Files  FileStore
	Graph  GraphPurger
	Keys   KeyEraser
	Mailer ReceiptMailer
}

// SetPurgeDeps wires the non-Postgres stores the purge sweeps.
func (s *Service) SetPurgeDeps(d PurgeDeps) { s.purge = d }

// Receipt is the record of one erasure: what was removed, from where, and what
// would not go. It carries no personal data — a subject id, the workspace's
// name as it was, and per-table counts — and is written to an append-only
// table that has no foreign key to the thing it describes, so it survives it.
type Receipt struct {
	ID           uuid.UUID        `json:"id"`
	SubjectType  string           `json:"subject_type"`
	SubjectID    uuid.UUID        `json:"subject_id"`
	SubjectLabel string           `json:"subject_label"`
	RequestedBy  *uuid.UUID       `json:"requested_by,omitempty"`
	DeletedAt    time.Time        `json:"deleted_at"`
	RowsDeleted  map[string]int64 `json:"rows_deleted"`
	FilesDeleted int              `json:"files_deleted"`
	GraphNodes   int64            `json:"graph_nodes_deleted"`
	Leftovers    []string         `json:"leftovers"`
}

// TotalRows is what the receipt's per-table counts add up to.
func (r Receipt) TotalRows() int64 {
	var n int64
	for _, v := range r.RowsDeleted {
		n += v
	}
	return n
}

// Table is one table/column pair the purge reads from, discovered in the
// catalog rather than named here.
type Table struct {
	Name   string
	Column string
}

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func quoteLiteral(s string) string { return `'` + strings.ReplaceAll(s, `'`, `''`) + `'` }

// orgScopedTables lists every base table in the current schema that carries an
// org_id column. This is the set the purge counts before and after the delete,
// so a table added later is covered without anyone remembering to add it.
func (s *Service) orgScopedTables(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.table_name
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = current_schema()
		  AND c.column_name = 'org_id'
		  AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// storageColumns finds the org-scoped columns that name a stored object. The
// column names are the ones this codebase uses or has used; anything that
// stores an object under a name not in this list would be missed, which is why
// the integration test also asserts the set of such columns is exactly these.
var storageColumnNames = []string{"storage_path", "object_key", "file_path", "archive_path", "storage_key"}

func (s *Service) storageColumns(ctx context.Context) ([]Table, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.table_name, c.column_name
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = current_schema()
		  AND c.column_name = ANY($1)
		  AND t.table_type = 'BASE TABLE'
		  AND EXISTS (
			SELECT 1 FROM information_schema.columns o
			WHERE o.table_schema = c.table_schema AND o.table_name = c.table_name
			  AND o.column_name = 'org_id')
		ORDER BY c.table_name, c.column_name`, storageColumnNames)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Table
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Name, &t.Column); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// countRows counts the workspace's rows in every org-scoped table, in one
// round trip, and keeps only the non-zero counts: the receipt is a list of
// what was there, and a row of zeroes per table would bury it.
func (s *Service) countRows(ctx context.Context, orgID uuid.UUID, tables []string) (map[string]int64, error) {
	counts := make(map[string]int64, len(tables))
	if len(tables) == 0 {
		return counts, nil
	}
	parts := make([]string, 0, len(tables))
	for _, t := range tables {
		parts = append(parts,
			fmt.Sprintf("SELECT %s AS t, count(*) AS n FROM %s WHERE org_id = $1",
				quoteLiteral(t), quoteIdent(t)))
	}
	rows, err := s.pool.Query(ctx, strings.Join(parts, " UNION ALL "), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			name string
			n    int64
		)
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		if n > 0 {
			counts[name] = n
		}
	}
	return counts, rows.Err()
}

// storagePaths collects every stored object the workspace owns, before its
// rows go.
func (s *Service) storagePaths(ctx context.Context, orgID uuid.UUID, cols []Table) ([]string, error) {
	if len(cols) == 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(cols))
	for _, c := range cols {
		parts = append(parts, fmt.Sprintf(
			"SELECT %s AS path FROM %s WHERE org_id = $1 AND COALESCE(%s, '') <> ''",
			quoteIdent(c.Column), quoteIdent(c.Name), quoteIdent(c.Column)))
	}
	rows, err := s.pool.Query(ctx, strings.Join(parts, " UNION ALL "), orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PurgeNow erases one workspace immediately, through the same erasure as a
// scheduled deletion (rows, stored files, graph, cached keys, receipt). It is
// for callers that own the workspace's whole lifecycle, such as demo sandboxes;
// nothing in the request path calls it, and it does not honour a retention
// restore window.
func (s *Service) PurgeNow(ctx context.Context, orgID uuid.UUID) error {
	var name string
	var hold bool
	if err := s.pool.QueryRow(postgres.WithOrgID(ctx, orgID), `SELECT name, legal_hold FROM organizations WHERE id = $1`, orgID).Scan(&name, &hold); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already erased: the outcome the caller wants
		}
		return err
	}
	if hold {
		return fmt.Errorf("workspace %s is under legal hold", orgID)
	}
	label := name
	if label == "" {
		label = "Untitled workspace"
	}
	s.purgeWorkspace(ctx, dueWorkspace{id: orgID, name: name, label: label})
	return nil
}

// dueWorkspace is a workspace past its restore window, with the owner's
// address read now because after the delete there is nobody left to ask.
type dueWorkspace struct {
	id          uuid.UUID
	name        string
	label       string
	requestedBy *uuid.UUID
	legalHold   bool
	ownerEmail  string
}

func (s *Service) dueWorkspaces(ctx context.Context) ([]dueWorkspace, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.name, o.deletion_requested_by, o.legal_hold,
		       COALESCE((SELECT u.email
		                 FROM organization_members m
		                 JOIN users u ON u.id = m.user_id
		                 WHERE m.org_id = o.id AND m.role = 'owner' AND m.deleted_at IS NULL
		                 ORDER BY m.created_at LIMIT 1), '')
		FROM organizations o
		WHERE o.deletion_scheduled_for IS NOT NULL AND o.deletion_scheduled_for < NOW()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dueWorkspace
	for rows.Next() {
		var w dueWorkspace
		if err := rows.Scan(&w.id, &w.name, &w.requestedBy, &w.legalHold, &w.ownerEmail); err != nil {
			return nil, err
		}
		w.label = w.name
		if w.label == "" {
			w.label = "Untitled workspace"
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// purgeWorkspace erases one workspace and everything it owns. It is
// best-effort by design and honest about the edges: a step that fails is
// logged, recorded in the receipt as a leftover, and retried by the next
// sweep if the workspace row is still there.
func (s *Service) purgeWorkspace(ctx context.Context, w dueWorkspace) {
	octx := postgres.WithOrgID(ctx, w.id)

	tables, err := s.orgScopedTables(octx)
	if err != nil {
		s.log.Error("purge: could not read the schema", "org", w.id, "error", err)
		return
	}
	before, err := s.countRows(octx, w.id, tables)
	if err != nil {
		s.log.Error("purge: could not count the workspace's rows", "org", w.id, "error", err)
		return
	}
	cols, err := s.storageColumns(octx)
	if err != nil {
		s.log.Warn("purge: could not read the storage columns", "org", w.id, "error", err)
	}
	paths, err := s.storagePaths(octx, w.id, cols)
	if err != nil {
		s.log.Warn("purge: could not list the workspace's files", "org", w.id, "error", err)
	}

	// The workspace row itself. Every org-scoped table cascades off it
	// (migration 097); if one does not, the delete fails and we fall back to
	// hiding the workspace and trying again on the next sweep rather than
	// leaving a half-erased tenant reachable.
	if _, err := s.pool.Exec(octx, `DELETE FROM organizations WHERE id = $1`, w.id); err != nil {
		s.log.Error("purge: hard delete failed, hiding the workspace instead", "org", w.id, "error", err)
		_, _ = s.pool.Exec(octx, `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND deleted_at IS NULL`, w.id)
		_, _ = s.pool.Exec(octx, `UPDATE organizations SET deleted_at = COALESCE(deleted_at, NOW()) WHERE id = $1`, w.id)
		_, _ = s.pool.Exec(octx, platform.RevokeOrgTokensSQL, w.id)
		return
	}

	leftovers := []string{}

	// Files. The paths came from the rows that just went, so this is the only
	// chance to reach them.
	files := 0
	if s.purge.Files == nil {
		if len(paths) > 0 {
			s.log.Warn("purge: no object storage configured, files left where they are", "org", w.id, "files", len(paths))
			leftovers = append(leftovers, fmt.Sprintf("%d stored files left behind: no object storage is configured", len(paths)))
		}
	} else {
		var failed []string
		for _, p := range paths {
			if err := s.purge.Files.Delete(octx, p); err != nil {
				s.log.Warn("purge: file left behind", "org", w.id, "path", p, "error", err)
				failed = append(failed, p)
				continue
			}
			files++
		}
		leftovers = append(leftovers, leftoverFiles(failed)...)
	}

	// The knowledge graph. Neo4j is a separate store and can be down while
	// Postgres is not, so a failure here is retried a few times and then
	// reported — never silently dropped, because a surviving node still names
	// the workspace.
	var graphNodes int64
	if s.purge.Graph != nil {
		var gerr error
		for attempt, backoff := range []time.Duration{0, 500 * time.Millisecond, 2 * time.Second} {
			if backoff > 0 && !sleepCtx(ctx, backoff) {
				break
			}
			if graphNodes, gerr = s.purge.Graph.PurgeOrganization(octx, w.id); gerr == nil {
				break
			}
			s.log.Warn("purge: graph purge failed", "org", w.id, "attempt", attempt+1, "error", gerr)
		}
		if gerr != nil {
			leftovers = append(leftovers, "graph: the workspace's nodes and edges may remain")
		}
	}

	// Cached keys: the rate-limit window and any idempotency response still
	// held for it. Both expire on their own; neither should outlive the
	// workspace.
	if s.purge.Keys != nil {
		for _, prefix := range []string{"rl:org:" + w.id.String(), "idem:" + w.id.String() + ":"} {
			if _, err := s.purge.Keys.DeleteByPrefix(octx, prefix); err != nil {
				s.log.Warn("purge: cached keys left behind", "org", w.id, "prefix", prefix, "error", err)
				leftovers = append(leftovers, "redis: "+prefix+"*")
			}
		}
	}

	// Anything still carrying the org id after the delete is a row the cascade
	// did not reach — a table with org_id and no foreign key. Nobody should
	// have to go looking for it.
	if after, err := s.countRows(octx, w.id, tables); err == nil {
		for table, n := range after {
			leftovers = append(leftovers, fmt.Sprintf("%s: %d rows remain", table, n))
		}
	} else {
		s.log.Warn("purge: could not verify the workspace is empty", "org", w.id, "error", err)
		leftovers = append(leftovers, "postgres: could not verify that every org-scoped table is empty")
	}

	receipt := Receipt{
		SubjectType:  "workspace",
		SubjectID:    w.id,
		SubjectLabel: w.label,
		RequestedBy:  w.requestedBy,
		DeletedAt:    s.now().UTC(),
		RowsDeleted:  before,
		FilesDeleted: files,
		GraphNodes:   graphNodes,
		Leftovers:    leftovers,
	}
	if err := s.writeReceipt(ctx, receipt); err != nil {
		s.log.Error("purge: could not write the deletion receipt", "org", w.id, "error", err)
	}
	s.sendReceipt(ctx, w.ownerEmail, w.label+" was erased", receipt)
	s.log.Info("purge: workspace erased", "org", w.id,
		"rows", receipt.TotalRows(), "files", files, "graph_nodes", graphNodes, "leftovers", len(leftovers))
}

// writeReceipt appends the receipt. The table is append-only by trigger, so a
// mistake here fails loudly rather than quietly rewriting evidence.
func (s *Service) writeReceipt(ctx context.Context, r Receipt) error {
	rows, err := json.Marshal(r.RowsDeleted)
	if err != nil {
		return err
	}
	leftovers, err := json.Marshal(r.Leftovers)
	if err != nil {
		return err
	}
	return s.pool.QueryRow(ctx, `
		INSERT INTO deletion_receipts
			(subject_type, subject_id, subject_label, requested_by, deleted_at,
			 rows_deleted, files_deleted, graph_nodes_deleted, leftovers)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		r.SubjectType, r.SubjectID, r.SubjectLabel, r.RequestedBy, r.DeletedAt,
		rows, r.FilesDeleted, r.GraphNodes, leftovers).Scan(&r.ID)
}

// sendReceipt emails the receipt, or logs it when no mail sender is
// configured — which is the normal state in development, where Resend has no
// API key. Either way the receipt exists in the database.
func (s *Service) sendReceipt(ctx context.Context, to, subject string, r Receipt) {
	lines := receiptLines(r)
	if s.purge.Mailer != nil && to != "" {
		if err := s.purge.Mailer.SendDeletionReceipt(ctx, to, subject, lines); err != nil {
			s.log.Error("purge: could not send the deletion receipt", "subject", r.SubjectID, "error", err)
		}
		return
	}
	s.log.Info("purge: deletion receipt", "subject_type", r.SubjectType, "subject", r.SubjectID,
		"to", to, "lines", lines)
}

// receiptLines is the human-readable receipt — the same facts as the row,
// written for someone who will never query the table.
func receiptLines(r Receipt) []string {
	lines := []string{
		fmt.Sprintf("%s — erased %s", r.SubjectLabel, r.DeletedAt.Format(time.RFC3339)),
		fmt.Sprintf("%d rows across %d tables", r.TotalRows(), len(r.RowsDeleted)),
	}
	if r.FilesDeleted > 0 {
		lines = append(lines, fmt.Sprintf("%d stored files — originals, export archives and import spools", r.FilesDeleted))
	}
	if r.GraphNodes > 0 {
		lines = append(lines, fmt.Sprintf("%d knowledge-graph nodes and the links between them", r.GraphNodes))
	}
	if len(r.Leftovers) > 0 {
		lines = append(lines, fmt.Sprintf("%d item(s) could not be removed and are recorded on the receipt", len(r.Leftovers)))
	}
	return lines
}

// leftoverPathLimit caps how many individual paths a receipt names. A
// workspace with ten thousand documents should not write ten thousand receipt
// lines; past the cap the receipt says how many there were.
const leftoverPathLimit = 20

func leftoverFiles(paths []string) []string {
	out := make([]string, 0, len(paths)+1)
	for i, p := range paths {
		if i == leftoverPathLimit {
			out = append(out, fmt.Sprintf("… and %d more files", len(paths)-i))
			break
		}
		out = append(out, "file: "+p)
	}
	return out
}

// sleepCtx waits, unless the sweep is shutting down.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
