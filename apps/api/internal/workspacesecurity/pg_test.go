package workspacesecurity

// The deletion tests, against Postgres (TEST_PG_DSN: a throwaway database with
// every migration applied), mirroring internal/push/integration_test.go's
// setup pattern.
//
// The stores a purge reaches beyond Postgres are fakes: what this package owes
// is not that Redis, Neo4j and object storage behave, but that it asked them to
// remove exactly the right things and wrote down whatever it could not. The
// real Neo4j path has its own live test (graph.TestPurgeOrganization_Live,
// gated on TEST_NEO4J_URI); the real object store is exercised here because a
// local directory is a real store.

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
	"company-brain/api/internal/infrastructure/storage/local"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type testEnv struct {
	pool   *pgxpool.Pool
	svc    *Service
	dir    string
	graph  *fakeGraph
	keys   *fakeKeys
	mailer *fakeMailer
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := postgrestest.Pool(t)

	dir := t.TempDir()
	e := &testEnv{
		pool:   pool,
		svc:    NewService(pool, nil, slog.New(slog.NewTextHandler(io.Discard, nil))),
		dir:    dir,
		graph:  &fakeGraph{nodes: 7},
		keys:   &fakeKeys{},
		mailer: &fakeMailer{},
	}
	e.svc.SetPurgeDeps(PurgeDeps{
		Files:  local.NewLocalStorage(dir),
		Graph:  e.graph,
		Keys:   e.keys,
		Mailer: e.mailer,
	})
	return e
}

/* --------------------------------------------------------------- fakes */

// fakeGraph stands in for Neo4j and records which workspaces it was asked to
// clear.
type fakeGraph struct {
	orgs  []uuid.UUID
	nodes int64
	err   error
}

func (g *fakeGraph) PurgeOrganization(_ context.Context, orgID uuid.UUID) (int64, error) {
	g.orgs = append(g.orgs, orgID)
	if g.err != nil {
		return 0, g.err
	}
	return g.nodes, nil
}

// fakeKeys stands in for Redis and records the prefixes it was asked to drop.
type fakeKeys struct {
	prefixes []string
	err      error
}

func (k *fakeKeys) DeleteByPrefix(_ context.Context, prefix string) (int64, error) {
	k.prefixes = append(k.prefixes, prefix)
	if k.err != nil {
		return 0, k.err
	}
	return 1, nil
}

// fakeMailer keeps the receipt that was emailed.
type fakeMailer struct {
	sent    int
	to      string
	subject string
	lines   []string
}

func (m *fakeMailer) SendDeletionReceipt(_ context.Context, to, subject string, lines []string) error {
	m.sent++
	m.to, m.subject, m.lines = to, subject, lines
	return nil
}

/* -------------------------------------------------------------- helpers */

// exec seeds a row in a table that carries no tenant policy — organizations,
// users, memberships, sessions. The bare context is enough because no policy
// is asking it anything.
func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("seed: %s: %v", firstLine(sql), err)
	}
}

// execOrg seeds a row in a table under row-level security, naming the workspace
// the row belongs to.
//
// The policy compares the row's org_id with app.current_org, and the pool takes
// that value from the context the connection is acquired under. A seeding call
// with a bare context therefore does not insert a row with an empty org — it is
// rejected, because WITH CHECK has nothing to compare against. This is the same
// reason the application cannot write a tenant row without knowing its tenant.
func (e *testEnv) execOrg(t *testing.T, org uuid.UUID, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(postgres.WithOrgID(context.Background(), org), sql, args...); err != nil {
		t.Fatalf("seed: %s: %v", firstLine(sql), err)
	}
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}

// seedOrg creates a workspace the way the product does — a row in
// organizations — because every org-scoped table now has a foreign key to it.
func (e *testEnv) seedOrg(t *testing.T, name string) uuid.UUID {
	t.Helper()
	org := uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, name)
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return org
}

func (e *testEnv) seedUser(t *testing.T, email string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	e.exec(t, `INSERT INTO users (id, email, name, password_hash, status) VALUES ($1, $2, 'U', 'x', 'active')`, id, email)
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}

// orgScopedTables reads the same catalog the purge reads, so a test that
// forgets a table cannot pass by looking at a shorter list than the code does.
func (e *testEnv) orgScopedTables(t *testing.T) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `
		SELECT c.table_name
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = 'public' AND c.column_name = 'org_id' AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name`)
	if err != nil {
		t.Fatalf("read the catalog: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

// count counts a workspace's rows in one table. It is scoped to that workspace:
// under row-level security an unscoped count of a tenant table is zero whatever
// the table holds, which would make every "the purge left nothing behind"
// assertion pass for the wrong reason.
func (e *testEnv) count(t *testing.T, table string, org uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := e.pool.QueryRow(postgres.WithOrgID(context.Background(), org),
		`SELECT count(*) FROM `+quoteIdent(table)+` WHERE org_id = $1`, org).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// writeFile puts a file where a stored path says it is.
func (e *testEnv) writeFile(t *testing.T, relPath string) {
	t.Helper()
	full := filepath.Join(e.dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) fileExists(t *testing.T, relPath string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(e.dir, relPath))
	return err == nil
}

/* -------------------------------------------------------------- receipts */

// storedReceipt is a deletion_receipts row as the table holds it.
type storedReceipt struct {
	ID           uuid.UUID
	SubjectType  string
	SubjectID    uuid.UUID
	SubjectLabel string
	RowsDeleted  map[string]int64
	FilesDeleted int
	GraphNodes   int64
	Leftovers    []string
}

func (e *testEnv) receiptFor(t *testing.T, subjectType string, subjectID uuid.UUID) *storedReceipt {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `
		SELECT id, subject_type, subject_id, subject_label, rows_deleted, files_deleted, graph_nodes_deleted, leftovers
		FROM deletion_receipts WHERE subject_type = $1 AND subject_id = $2
		ORDER BY deleted_at DESC`, subjectType, subjectID)
	if err != nil {
		t.Fatalf("read the receipt: %v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return nil
	}
	var (
		r        storedReceipt
		rowsJSON []byte
		leftJSON []byte
	)
	if err := rows.Scan(&r.ID, &r.SubjectType, &r.SubjectID, &r.SubjectLabel, &rowsJSON, &r.FilesDeleted, &r.GraphNodes, &leftJSON); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rowsJSON, &r.RowsDeleted); err != nil {
		t.Fatalf("receipt rows_deleted: %v", err)
	}
	if err := json.Unmarshal(leftJSON, &r.Leftovers); err != nil {
		t.Fatalf("receipt leftovers: %v", err)
	}
	t.Cleanup(func() {
		// The table is append-only against the application; a test database
		// still has to be able to clean up after itself, so the trigger comes
		// off for the delete and goes straight back on.
		_, _ = e.pool.Exec(context.Background(), `ALTER TABLE deletion_receipts DISABLE TRIGGER trg_deletion_receipts_append_only`)
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM deletion_receipts WHERE id = $1`, r.ID)
		_, _ = e.pool.Exec(context.Background(), `ALTER TABLE deletion_receipts ENABLE TRIGGER trg_deletion_receipts_append_only`)
	})
	return &r
}
