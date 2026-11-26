package postgres

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The migrator is the one thing in the API that every deploy depends on and
// that nothing else exercises, so these run against a real server (the same
// TEST_PG_DSN the rest of the suite uses) in a database created for the test
// and dropped afterwards.

func migratorTestLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// freshDatabase creates an empty database and returns a client connected to it.
// A whole database, not a schema: PendingMigrations looks for
// public.schema_migrations by name, so a temporary schema would not be seen.
func freshDatabase(t *testing.T) *Client {
	t.Helper()

	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_PG_DSN is required in CI; the migrator integration test must not skip silently")
		}
		t.Skip("TEST_PG_DSN not set; skipping migrator integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to the test server: %v", err)
	}

	// 63 is Postgres's identifier limit; the uuid suffix keeps concurrent runs
	// and leftovers from colliding.
	name := "breno_migrate_test_" + uuid.New().String()[:8]
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close(ctx)
		t.Fatalf("create test database: %v", err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatalf("close the admin connection: %v", err)
	}

	testDSN, err := replaceDatabase(dsn, name)
	if err != nil {
		t.Fatalf("rewrite the test dsn: %v", err)
	}

	client, err := NewClientWithDSN(ctx, testDSN, migratorTestLog())
	if err != nil {
		t.Fatalf("connect to %s: %v", name, err)
	}

	t.Cleanup(func() {
		client.Close()
		// A fresh connection: the pool above is already closed, and DROP
		// DATABASE cannot run from inside the database being dropped.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		admin, err := pgx.Connect(cleanupCtx, dsn)
		if err != nil {
			t.Logf("could not open a cleanup connection; leaving %s behind: %v", name, err)
			return
		}
		defer admin.Close(cleanupCtx)
		// FORCE terminates any connection we failed to close.
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("could not drop %s: %v", name, err)
		}
	})

	return client
}

// replaceDatabase swaps the database name in a DSN.
//
// Parsed as a URL rather than assembled from components so that the parts we
// are not changing — credentials with punctuation in them, sslmode, any other
// option — survive exactly as given.
func replaceDatabase(dsn, name string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("parse the test dsn: %w", err)
	}
	if u.Scheme == "" {
		return "", fmt.Errorf("TEST_PG_DSN must be a URL (postgres://...), got a keyword/value string")
	}
	u.Path = "/" + name
	return u.String(), nil
}

func countApplied(t *testing.T, client *Client) int {
	t.Helper()
	var n int
	if err := client.Pool.QueryRow(context.Background(),
		"SELECT count(*) FROM schema_migrations").Scan(&n); err != nil {
		t.Fatalf("count applied migrations: %v", err)
	}
	return n
}

func onDiskCount(t *testing.T) int {
	t.Helper()
	dir, err := migrationsDir()
	if err != nil {
		t.Fatalf("find migrations: %v", err)
	}
	files, err := migrationFiles(dir)
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	return len(files)
}

// TestMigrations_ApplyFromEmptyThenAreIdempotent is the deploy path: an empty
// database becomes current, and running the migrator again — which a deploy
// does every time, and a retried Job does twice — changes nothing.
func TestMigrations_ApplyFromEmptyThenAreIdempotent(t *testing.T) {
	client := freshDatabase(t)
	ctx := context.Background()

	onDisk := onDiskCount(t)
	if onDisk == 0 {
		t.Fatal("no migration files found; the search path is wrong")
	}

	pending, err := PendingMigrations(ctx, client)
	if err != nil {
		t.Fatalf("pending on an empty database: %v", err)
	}
	if len(pending) != onDisk {
		t.Fatalf("empty database reported %d pending migrations, want all %d", len(pending), onDisk)
	}

	if err := RunMigrations(client, migratorTestLog()); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	if got := countApplied(t, client); got != onDisk {
		t.Fatalf("applied %d migrations, want %d", got, onDisk)
	}

	pending, err = PendingMigrations(ctx, client)
	if err != nil {
		t.Fatalf("pending after applying: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("still pending after a successful run: %v", pending)
	}

	// The second run is what a retried deploy does.
	if err := RunMigrations(client, migratorTestLog()); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if got := countApplied(t, client); got != onDisk {
		t.Fatalf("second run left %d applied rows, want %d", got, onDisk)
	}
}

// TestMigrations_PendingDetectsABehindSchema is the check the API performs at
// startup: dropping one row from schema_migrations is exactly the state a
// database is in when a build ships ahead of its migration.
func TestMigrations_PendingDetectsABehindSchema(t *testing.T) {
	client := freshDatabase(t)
	ctx := context.Background()

	if err := RunMigrations(client, migratorTestLog()); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	dir, err := migrationsDir()
	if err != nil {
		t.Fatalf("find migrations: %v", err)
	}
	files, err := migrationFiles(dir)
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	newest := files[len(files)-1]

	if _, err := client.Pool.Exec(ctx,
		"DELETE FROM schema_migrations WHERE version = $1", newest); err != nil {
		t.Fatalf("forget %s: %v", newest, err)
	}

	pending, err := PendingMigrations(ctx, client)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(pending) != 1 || pending[0] != newest {
		t.Fatalf("pending = %v, want exactly [%s]", pending, newest)
	}
}

// TestMigrations_AdvisoryLockSerialisesRuns is why the lock exists. Two
// migrators starting together — a rolling update, or a retried pre-deploy Job
// whose first attempt is still running — both read an empty schema_migrations
// and both try to create the same tables. One of them must wait.
func TestMigrations_AdvisoryLockSerialisesRuns(t *testing.T) {
	client := freshDatabase(t)
	ctx := context.Background()

	// Hold the lock from a separate connection, in the same database — advisory
	// locks are per-database — the way a competing migrator would, and keep it
	// until the assertion below is done with it.
	holder := holderFor(t, client)
	defer holder.Close(context.Background())

	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		t.Fatalf("take the lock: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- RunMigrations(client, migratorTestLog()) }()

	// It must still be waiting. A run against an empty database takes well
	// under a second, so "still running" after a second means it blocked.
	select {
	case err := <-done:
		t.Fatalf("RunMigrations returned while the lock was held (err=%v)", err)
	case <-time.After(time.Second):
	}

	// And it must be blocked on the lock specifically, not merely slow.
	var waiting int
	if err := client.Pool.QueryRow(ctx,
		"SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted").Scan(&waiting); err != nil {
		t.Fatalf("inspect pg_locks: %v", err)
	}
	if waiting == 0 {
		t.Fatal("no backend is waiting on an advisory lock; the migrator is not queueing behind it")
	}

	if _, err := holder.Exec(ctx, "SELECT pg_advisory_unlock($1)", migrationLockKey); err != nil {
		t.Fatalf("release the lock: %v", err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunMigrations after the lock was released: %v", err)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("RunMigrations did not proceed after the lock was released")
	}

	if got, want := countApplied(t, client), onDiskCount(t); got != want {
		t.Fatalf("applied %d migrations, want %d", got, want)
	}
}

// holderFor opens a single connection to the test database, separate from the
// client's pool, so a test can hold the migration lock without borrowing from
// the pool the migrator is about to use.
func holderFor(t *testing.T, client *Client) *pgx.Conn {
	t.Helper()
	var dbName string
	if err := client.Pool.QueryRow(context.Background(),
		"SELECT current_database()").Scan(&dbName); err != nil {
		t.Fatalf("read the database name: %v", err)
	}
	testDSN, err := replaceDatabase(os.Getenv("TEST_PG_DSN"), dbName)
	if err != nil {
		t.Fatalf("rewrite the dsn: %v", err)
	}
	conn, err := pgx.Connect(context.Background(), testDSN)
	if err != nil {
		t.Fatalf("open the lock holder: %v", err)
	}
	return conn
}
