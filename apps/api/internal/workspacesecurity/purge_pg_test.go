package workspacesecurity

// The workspace purge's acceptance test, and the schema contract that keeps it
// true.
//
// Two facts together are what make the erasure complete, and neither alone is
// enough. `TestEveryOrgTableCascades` proves that every table carrying org_id
// is reachable from DELETE FROM organizations — so a table added next year is
// deleted without anyone remembering it. The purge test proves the cascade
// really does reach rows, and that everything the cascade cannot reach — stored
// files, the graph, cached keys — is swept and accounted for in a receipt that
// outlives the workspace.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestEveryOrgTableCascades is the guard migration 097 promises: a table with
// org_id but no ON DELETE CASCADE foreign key to organizations is a table the
// purge cannot reach by deleting the workspace, and nobody would find out
// until a customer asked. It fails on the first such table, by name.
func TestEveryOrgTableCascades(t *testing.T) {
	e := newTestEnv(t)
	// pg_catalog, not information_schema. information_schema.constraint_column_usage
	// filters on ownership of the table a foreign key points AT, so a role that
	// owns nothing — the application role, and the role this suite runs as when
	// row-level security is enforced — sees every constraint's columns as absent
	// and every table below as unreachable. That would make this test fail for a
	// reason that has nothing to do with the schema, on exactly the role it
	// exists to protect.
	rows, err := e.pool.Query(context.Background(), `
		SELECT t.relname,
		       COALESCE((
		         SELECT CASE c.confdeltype
		                  WHEN 'c' THEN 'CASCADE'
		                  WHEN 'n' THEN 'SET NULL'
		                  WHEN 'd' THEN 'SET DEFAULT'
		                  WHEN 'r' THEN 'RESTRICT'
		                  ELSE 'NO ACTION'
		                END
		         FROM pg_constraint c
		         JOIN pg_class rt ON rt.oid = c.confrelid
		         JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
		         WHERE c.contype = 'f'
		           AND c.conrelid = t.oid
		           AND a.attname = 'org_id'
		           AND rt.relname = 'organizations'
		         LIMIT 1
		       ), '') AS rule
		FROM pg_class t
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_attribute col ON col.attrelid = t.oid AND col.attname = 'org_id' AND NOT col.attisdropped
		WHERE n.nspname = 'public' AND t.relkind = 'r'
		ORDER BY t.relname`)
	if err != nil {
		t.Fatalf("read the catalog: %v", err)
	}
	defer rows.Close()

	var (
		total  int
		broken []string
	)
	for rows.Next() {
		var table, rule string
		if err := rows.Scan(&table, &rule); err != nil {
			t.Fatal(err)
		}
		total++
		if table == "demo_sandboxes" {
			// Deliberate exception: the registry row outlives the workspace and
			// is the evidence that the sandbox was wiped. It is not tenant data.
			continue
		}
		if rule != "CASCADE" {
			if rule == "" {
				rule = "no foreign key"
			}
			broken = append(broken, table+" ("+rule+")")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Fatal("no org-scoped tables found — the catalog query, not the schema, is what broke")
	}
	if len(broken) > 0 {
		t.Errorf("these tables carry org_id but deleting the workspace would leave their rows behind: %s\n"+
			"add ON DELETE CASCADE to their organizations foreign key (migrations/postgres), "+
			"so the purge cannot miss them", strings.Join(broken, ", "))
	}
}

// TestStorageColumnsAreKnown pins the set of columns that name a stored object.
// The purge finds files by these names; a column that stores a path under a
// name not on the list would be left in object storage with nothing pointing at
// it, so a new one has to fail here and be added to storageColumnNames.
func TestStorageColumnsAreKnown(t *testing.T) {
	e := newTestEnv(t)
	cols, err := e.svc.storageColumns(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range cols {
		got[c.Name+"."+c.Column] = true
	}
	want := map[string]bool{
		"documents.storage_path":   true,
		"export_jobs.storage_path": true,
		"import_jobs.storage_path": true,
	}
	for k := range want {
		if !got[k] {
			t.Errorf("%s is missing from the storage columns — either the column was dropped or storageColumnNames is stale", k)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("%s names a stored object and is not in this test's list: check storageColumnNames covers it, then add it here", k)
		}
	}
}

/* --------------------------------------------------------- the purge itself */

// seededWorkspace is what a seeded workspace contained, so the receipt can be
// held to it row by row.
type seededWorkspace struct {
	rows  map[string]int64
	paths []string
}

// seedWorkspace fills a workspace with one row in each of the tables the
// product actually writes through — documents and their versions, the jobs
// that hold stored files, memory and decisions, agents and routines, billing,
// audit and the outbox — and puts a file on disk for each stored path.
func (e *testEnv) seedWorkspace(t *testing.T, org, user uuid.UUID, tag string) seededWorkspace {
	t.Helper()
	e.exec(t, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, org, user)

	paths := []string{
		"originals/" + org.String() + "/" + tag + "-a.txt",
		"exports/" + org.String() + "/" + tag + ".zip",
		"imports/" + org.String() + "/" + tag + ".zip",
	}
	for _, p := range paths {
		e.writeFile(t, p)
	}
	docID, spaceID, agentID, routineID := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	// Tenant rows are seeded under the workspace they belong to, because the
	// policy compares the row's org_id with the connection's app.current_org and
	// rejects the insert when nothing set it. The rows below that go through
	// `exec` are in tables migration 100 deliberately leaves unpoliced — the
	// work queues the dispatcher claims across every workspace, the billing
	// tables the provider's webhook writes with no session, and the token
	// lookups that run before the tenant is known.
	e.execOrg(t, org, `INSERT INTO documents (id, org_id, title, content_hash, status, storage_path, created_by, visibility)
		VALUES ($1, $2, 'Shared note', $3, 'uploaded', $4, $5, 'workspace')`,
		docID, org, "hash-"+tag, paths[0], user)
	e.execOrg(t, org, `INSERT INTO documents (org_id, title, content_hash, status, created_by, visibility)
		VALUES ($1, 'A private note', $2, 'uploaded', $3, 'private')`, org, "hash-"+tag+"-priv", user)
	e.execOrg(t, org, `INSERT INTO document_versions (org_id, doc_id, version, text) VALUES ($1, $2, 1, 'v1')`, org, docID)
	e.exec(t, `INSERT INTO export_jobs (org_id, requested_by, scope, storage_path) VALUES ($1, $2, 'workspace', $3)`, org, user, paths[1])
	e.exec(t, `INSERT INTO import_jobs (org_id, requested_by, storage_path) VALUES ($1, $2, $3)`, org, user, paths[2])
	e.execOrg(t, org, `INSERT INTO knowledge_spaces (id, org_id, slug, name, created_by) VALUES ($1, $2, $3, 'Space', $4)`,
		spaceID, org, "space-"+tag, user)
	e.execOrg(t, org, `INSERT INTO agent_definitions (id, org_id, name, runtime) VALUES ($1, $2, 'Researcher', 'builtin')`, agentID, org)
	e.execOrg(t, org, `INSERT INTO agent_versions (definition_id, org_id, version) VALUES ($1, $2, 1)`, agentID, org)
	e.execOrg(t, org, `INSERT INTO routines (id, org_id, owner_id, name, agent_definition_id, instructions, schedule_kind, next_run_at)
		VALUES ($1, $2, $3, 'Weekly digest', $4, 'summarise the week', 'weekly', NOW())`,
		routineID, org, user, agentID)
	e.execOrg(t, org, `INSERT INTO routine_runs (org_id, routine_id, trigger, scheduled_for) VALUES ($1, $2, 'schedule', NOW())`, org, routineID)
	e.execOrg(t, org, `INSERT INTO decision_memory (org_id, decision_name, rationale) VALUES ($1, 'Adopt Postgres', 'team expertise')`, org)
	e.execOrg(t, org, `INSERT INTO memory_records (org_id, layer, key, value, status) VALUES ($1, 'working', $2, '{}', 'observed')`, org, "key-"+tag)
	e.exec(t, `INSERT INTO coin_wallets (org_id) VALUES ($1)`, org)
	e.exec(t, `INSERT INTO coin_ledger (org_id, kind, amount, idempotency_key) VALUES ($1, 'grant', 100, $2)`, org, "idem-"+tag)
	e.execOrg(t, org, `INSERT INTO usage_events (org_id, metric) VALUES ($1, 'rag_query')`, org)
	e.execOrg(t, org, `INSERT INTO trust_alerts (org_id, alert_type, severity, message) VALUES ($1, 'conflict', 'medium', 'two sources disagree')`, org)
	e.execOrg(t, org, `INSERT INTO audit_logs (org_id, action, resource_type, outcome) VALUES ($1, 'document.created', 'document', 'success')`, org)
	e.exec(t, `INSERT INTO mcp_access_tokens (org_id, user_id, name, token_hash) VALUES ($1, $2, 'Claude', $3)`, org, user, "tok-"+tag)
	e.exec(t, `INSERT INTO event_outbox (event_type, payload, org_id) VALUES ('system.booted', '{}', $1)`, org)

	// One row each, which is what the receipt should report.
	rows := map[string]int64{"documents": 2}
	for _, table := range []string{
		"document_versions", "export_jobs", "import_jobs", "knowledge_spaces",
		"agent_definitions", "agent_versions", "routines", "routine_runs",
		"decision_memory", "memory_records", "coin_wallets", "coin_ledger",
		"usage_events", "trust_alerts", "audit_logs", "mcp_access_tokens", "event_outbox",
	} {
		rows[table] = 1
	}
	return seededWorkspace{rows: rows, paths: paths}
}

// leftoverProbeTable is test scaffolding: a table with org_id and no foreign
// key, standing in for the mistake migration 097 exists to prevent. It is the
// one table the purge is expected to leave a row in, and the receipt is
// expected to say so. Created and dropped inside TestPurgeLeavesNothingBehind,
// and package tests run one at a time, so the schema contract above never sees
// it.
const leftoverProbeTable = "zz_leftover_probe"

func TestPurgeLeavesNothingBehind(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Doomed Workspace")
	control := e.seedOrg(t, "Bystander Workspace")
	owner := e.seedUser(t, "owner@example.com")

	seeded := e.seedWorkspace(t, org, owner, "doomed")
	bystander := e.seedWorkspace(t, control, owner, "bystander")

	e.exec(t, `CREATE TABLE `+leftoverProbeTable+` (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), org_id uuid NOT NULL)`)
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+leftoverProbeTable) })
	e.exec(t, `INSERT INTO `+leftoverProbeTable+` (org_id) VALUES ($1)`, org)

	// Every org-scoped table as the schema stands today — read before the purge
	// so the assertion afterwards covers all of them, seeded or not.
	tables := e.orgScopedTables(t)

	e.exec(t, `UPDATE organizations SET deletion_scheduled_for = NOW() - INTERVAL '1 minute',
		deletion_requested_by = $2, legal_hold = FALSE WHERE id = $1`, org, owner)

	e.svc.PurgeDeleted(ctx)

	t.Run("the workspace row is gone", func(t *testing.T) {
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE id = $1`, org).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Error("the organization row survived its own purge")
		}
	})

	t.Run("no org-scoped table has a row left", func(t *testing.T) {
		var left []string
		for _, table := range tables {
			if table == leftoverProbeTable {
				continue // scaffolding, and deliberately the one row that survives
			}
			if n := e.count(t, table, org); n != 0 {
				left = append(left, table+"="+strconv.FormatInt(n, 10))
			}
		}
		if len(left) > 0 {
			t.Errorf("rows remain in: %s", strings.Join(left, ", "))
		}
	})

	t.Run("the other workspace is untouched", func(t *testing.T) {
		for table, want := range bystander.rows {
			if n := e.count(t, table, control); n != want {
				t.Errorf("%s: bystander workspace has %d rows, want %d — the purge reached past its own tenant", table, n, want)
			}
		}
		for _, p := range bystander.paths {
			if !e.fileExists(t, p) {
				t.Errorf("bystander file %s was deleted", p)
			}
		}
	})

	t.Run("files are gone from storage", func(t *testing.T) {
		for _, p := range seeded.paths {
			if e.fileExists(t, p) {
				t.Errorf("stored file %s survives the workspace it belonged to", p)
			}
		}
	})

	t.Run("the graph was cleared for this workspace and no other", func(t *testing.T) {
		if len(e.graph.orgs) != 1 || e.graph.orgs[0] != org {
			t.Errorf("graph purge asked for %v, want exactly [%s]", e.graph.orgs, org)
		}
	})

	t.Run("the cached keys were dropped", func(t *testing.T) {
		joined := strings.Join(e.keys.prefixes, " ")
		for _, want := range []string{"rl:org:" + org.String(), "idem:" + org.String() + ":"} {
			if !strings.Contains(joined, want) {
				t.Errorf("prefix %s was never erased (asked for: %v)", want, e.keys.prefixes)
			}
		}
		if strings.Contains(joined, control.String()) {
			t.Errorf("the purge erased keys belonging to another workspace: %v", e.keys.prefixes)
		}
	})

	r := e.receiptFor(t, "workspace", org)
	if r == nil {
		t.Fatal("no deletion receipt was written — the erasure is unrecorded")
	}

	t.Run("the receipt counts what was there", func(t *testing.T) {
		for table, want := range seeded.rows {
			if got := r.RowsDeleted[table]; got != want {
				t.Errorf("receipt says %s=%d, want %d", table, got, want)
			}
		}
		if r.FilesDeleted != len(seeded.paths) {
			t.Errorf("receipt says %d files, want %d", r.FilesDeleted, len(seeded.paths))
		}
		if r.GraphNodes != e.graph.nodes {
			t.Errorf("receipt says %d graph nodes, want %d", r.GraphNodes, e.graph.nodes)
		}
		if r.SubjectLabel != "Doomed Workspace" {
			t.Errorf("receipt label = %q, want the workspace's name as it was", r.SubjectLabel)
		}
	})

	t.Run("the receipt admits what it could not remove", func(t *testing.T) {
		joined := strings.Join(r.Leftovers, "; ")
		if !strings.Contains(joined, leftoverProbeTable) {
			t.Errorf("a table with org_id and no foreign key left rows behind and the receipt does not say so: %v", r.Leftovers)
		}
	})

	t.Run("the receipt names who asked", func(t *testing.T) {
		var requestedBy *uuid.UUID
		if err := e.pool.QueryRow(ctx, `SELECT requested_by FROM deletion_receipts WHERE id = $1`, r.ID).Scan(&requestedBy); err != nil {
			t.Fatal(err)
		}
		if requestedBy == nil || *requestedBy != owner {
			t.Errorf("receipt requested_by = %v, want the owner who scheduled the deletion", requestedBy)
		}
	})

	t.Run("the receipt is emailed to the owner", func(t *testing.T) {
		if e.mailer.sent != 1 {
			t.Fatalf("receipt emails sent = %d, want 1", e.mailer.sent)
		}
		if e.mailer.to != "owner@example.com" {
			t.Errorf("receipt sent to %q, want the workspace owner's address read before the delete", e.mailer.to)
		}
		if len(e.mailer.lines) == 0 || !strings.Contains(e.mailer.subject, "Doomed Workspace") {
			t.Errorf("receipt email looks empty: subject=%q lines=%v", e.mailer.subject, e.mailer.lines)
		}
	})

	t.Run("the receipt cannot be edited or deleted", func(t *testing.T) {
		if _, err := e.pool.Exec(ctx, `UPDATE deletion_receipts SET subject_label = 'rewritten' WHERE id = $1`, r.ID); err == nil {
			t.Error("a deletion receipt was updated — receipts are evidence and the table has to refuse that")
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM deletion_receipts WHERE id = $1`, r.ID); err == nil {
			t.Error("a deletion receipt was deleted — nothing should be able to erase the record of an erasure")
		}
	})
}

// TestPurgeStopsAtLegalHold: a workspace under legal hold is not the sweeper's
// to destroy, no matter how long ago its deletion was scheduled.
func TestPurgeStopsAtLegalHold(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Held Workspace")
	owner := e.seedUser(t, "held@example.com")
	seeded := e.seedWorkspace(t, org, owner, "held")

	e.exec(t, `UPDATE organizations SET deletion_scheduled_for = NOW() - INTERVAL '1 minute', legal_hold = TRUE WHERE id = $1`, org)

	e.svc.PurgeDeleted(ctx)

	if n := e.count(t, "documents", org); n != 2 {
		t.Errorf("documents = %d after a held workspace was swept, want its 2 still there", n)
	}
	for _, p := range seeded.paths {
		if !e.fileExists(t, p) {
			t.Errorf("stored file %s was deleted from a held workspace", p)
		}
	}
	if len(e.graph.orgs) != 0 {
		t.Errorf("the graph was purged for a held workspace: %v", e.graph.orgs)
	}
	if r := e.receiptFor(t, "workspace", org); r != nil {
		t.Error("a deletion receipt was written for a workspace that was not deleted")
	}
}

// TestPurgeHonestWhenStoresAreMissing: with no object storage, no graph and no
// Redis configured, the purge still erases the workspace and says on the
// receipt what it could not reach — a completeness it does not have would be
// worse than the leftovers.
func TestPurgeHonestWhenStoresAreMissing(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Unreachable Stores")
	owner := e.seedUser(t, "nobody@example.com")
	seeded := e.seedWorkspace(t, org, owner, "unreachable")

	e.svc.SetPurgeDeps(PurgeDeps{}) // nothing wired
	e.exec(t, `UPDATE organizations SET deletion_scheduled_for = NOW() - INTERVAL '1 minute' WHERE id = $1`, org)

	e.svc.PurgeDeleted(ctx)

	tables := e.orgScopedTables(t)
	for _, table := range tables {
		if n := e.count(t, table, org); n != 0 {
			t.Errorf("%s = %d rows after the purge, want 0", table, n)
		}
	}
	for _, p := range seeded.paths {
		if !e.fileExists(t, p) {
			t.Fatalf("file %s went missing, but no object store was configured", p)
		}
	}
	r := e.receiptFor(t, "workspace", org)
	if r == nil {
		t.Fatal("no receipt written")
	}
	joined := strings.Join(r.Leftovers, "; ")
	if !strings.Contains(joined, "no object storage is configured") {
		t.Errorf("receipt does not say the files were left behind: %v", r.Leftovers)
	}
}

// TestPurgeReportsTheGraphWhenItFails: Neo4j can be down while Postgres is not.
// The node count coming back as an error must reach the receipt rather than
// being swallowed — a surviving node still names the workspace.
func TestPurgeReportsTheGraphWhenItFails(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Graph Down")
	e.seedUser(t, "graph@example.com")
	e.graph.err = context.DeadlineExceeded
	e.exec(t, `UPDATE organizations SET deletion_scheduled_for = NOW() - INTERVAL '1 minute' WHERE id = $1`, org)

	e.svc.PurgeDeleted(ctx)

	r := e.receiptFor(t, "workspace", org)
	if r == nil {
		t.Fatal("no receipt written")
	}
	if !strings.Contains(strings.Join(r.Leftovers, "; "), "graph:") {
		t.Errorf("the graph purge failed and the receipt does not mention it: %v", r.Leftovers)
	}
	if attempts := len(e.graph.orgs); attempts != 3 {
		t.Errorf("graph purge attempted %d times, want the 3 tries the retry list calls for", attempts)
	}
}

// TestPurgeReportsFilesItCouldNotDelete: a file the store refuses to delete is
// named on the receipt, up to a cap.
func TestPurgeReportsFilesItCouldNotDelete(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	org := e.seedOrg(t, "Stubborn Files")
	owner := e.seedUser(t, "files@example.com")
	e.seedWorkspace(t, org, owner, "stubborn")

	// A store that refuses everything, standing in for a bucket that is
	// unreachable or a path the store will not accept.
	e.svc.SetPurgeDeps(PurgeDeps{Files: failingStore{}, Mailer: e.mailer})
	e.exec(t, `UPDATE organizations SET deletion_scheduled_for = NOW() - INTERVAL '1 minute' WHERE id = $1`, org)

	e.svc.PurgeDeleted(ctx)

	r := e.receiptFor(t, "workspace", org)
	if r == nil {
		t.Fatal("no receipt written")
	}
	joined := strings.Join(r.Leftovers, "; ")
	if !strings.Contains(joined, "file: ") {
		t.Errorf("files the store refused to delete are not named on the receipt: %v", r.Leftovers)
	}
	if r.FilesDeleted != 0 {
		t.Errorf("receipt claims %d files deleted, but the store deleted none", r.FilesDeleted)
	}
}

type failingStore struct{}

func (failingStore) Delete(context.Context, string) error {
	return os.ErrPermission
}
