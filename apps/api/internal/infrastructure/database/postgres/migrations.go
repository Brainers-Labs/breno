package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// migrationLockKey is the advisory lock every migrator takes before touching
// the schema. Any 64-bit value works as long as it is the same on every host;
// this one spells "breno" in ASCII so a human reading pg_locks can tell what
// is holding it. Without it, two replicas starting at once (or a pre-deploy
// Job racing a rolling update) both read an empty schema_migrations and both
// try to apply the same migration — which is how a CREATE TABLE ends up
// half-applied on one of them.
const migrationLockKey int64 = 0x6272656e6f

// migrationTimeout bounds a whole migration run. Generous: schema changes on
// a populated table are legitimately slow, and the alternative to waiting is
// a half-migrated database. It is not a substitute for the advisory lock —
// it is what stops a wedged run from holding the lock forever.
const migrationTimeout = 10 * time.Minute

// RunMigrations applies every unapplied migration in order, holding an
// advisory lock for the duration so concurrent migrators queue instead of
// racing.
func RunMigrations(client *Client, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()
	return withMigrationLock(ctx, client, log, func(ctx context.Context) error {
		return applyPending(ctx, client, log)
	})
}

// withMigrationLock runs fn while holding the migration advisory lock.
//
// The lock is taken on a dedicated pooled connection and released on that same
// connection: pg_advisory_lock is session-scoped, so taking it from a pool
// without pinning the connection would hold it on a connection somebody else
// then uses to unlock — or hold it forever after Release, with no session left
// to end it.
func withMigrationLock(ctx context.Context, client *Client, log *slog.Logger, fn func(context.Context) error) error {
	conn, err := client.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("failed to acquire a connection for the migration lock: %w", err)
	}
	// Deferred first, so it runs last: the unlock below must happen while the
	// connection is still ours.
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("failed to take the migration advisory lock: %w", err)
	}
	defer func() {
		// A fresh context: the caller's is likely already done or cancelled,
		// and a lock we cannot release is a lock the next deploy waits on. If
		// this fails the session ends with conn.Release and Postgres drops the
		// lock with it, so the failure is recoverable either way — but say so.
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(uctx, "SELECT pg_advisory_unlock($1)", migrationLockKey); err != nil {
			log.Warn("could not release the migration advisory lock; the session will drop it",
				slog.Any("error", err))
		}
	}()

	log.Debug("migration advisory lock held")
	return fn(ctx)
}

// PendingMigrations lists the migration files that are on disk but not in the
// database's schema_migrations table. The API calls it at startup to refuse to
// serve traffic on a schema it was not built against — the alternative is a
// running API whose queries reference a column that does not exist yet.
func PendingMigrations(ctx context.Context, client *Client) ([]string, error) {
	dir, err := migrationsDir()
	if err != nil {
		return nil, err
	}
	onDisk, err := migrationFiles(dir)
	if err != nil {
		return nil, err
	}

	// An empty database has no schema_migrations table at all, which is not an
	// error here — it means every migration is pending.
	var hasTable *string
	if err := client.Pool.QueryRow(ctx,
		"SELECT to_regclass('public.schema_migrations')::text").Scan(&hasTable); err != nil {
		return nil, fmt.Errorf("failed to check for the schema_migrations table: %w", err)
	}
	if hasTable == nil {
		return onDisk, nil
	}

	rows, err := client.Pool.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("failed to query applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var pending []string
	for _, filename := range onDisk {
		if !applied[filename] {
			pending = append(pending, filename)
		}
	}
	return pending, nil
}

func applyPending(ctx context.Context, client *Client, log *slog.Logger) error {
	// 1. Create the audit table that records what has been applied.
	setupTable := `
	CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(255) PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := client.Pool.Exec(ctx, setupTable); err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	dirPath, err := migrationsDir()
	if err != nil {
		return err
	}
	migrationFiles, err := migrationFiles(dirPath)
	if err != nil {
		return err
	}

	// 2. Fetch what has already run.
	appliedRows, err := client.Pool.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("failed to query applied migrations: %w", err)
	}
	defer appliedRows.Close()

	applied := make(map[string]bool)
	for appliedRows.Next() {
		var version string
		if err := appliedRows.Scan(&version); err != nil {
			return err
		}
		applied[version] = true
	}
	if err := appliedRows.Err(); err != nil {
		return err
	}

	// 3. Apply the rest, one transaction each: a migration that fails leaves
	// the database at the last one that succeeded, never half-way through the
	// file that broke.
	for _, filename := range migrationFiles {
		if applied[filename] {
			continue
		}

		log.Info("Applying PostgreSQL database migration", slog.String("file", filename))
		filePath := filepath.Join(dirPath, filename)
		content, err := os.ReadFile(filePath) // #nosec G304 -- filename comes from the migration directory listing
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", filename, err)
		}

		tx, err := client.Pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("failed to begin transaction for %s: %w", filename, err)
		}

		if _, err := tx.Exec(ctx, string(content)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration failure running script %s: %w", filename, err)
		}

		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", filename); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("failed to record migration audit version for %s: %w", filename, err)
		}

		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("failed to commit transaction for %s: %w", filename, err)
		}
		log.Info("PostgreSQL migration applied successfully", slog.String("file", filename))
	}

	log.Info("PostgreSQL migrations check complete")
	return nil
}

// migrationsDir walks up from the working directory looking for
// migrations/postgres.
//
// A fixed list of relative paths was the obvious thing and the wrong one: it
// has to be edited every time a caller moves, and when it is missed the failure
// is a startup error in whatever command happened to be deepest in the tree
// rather than in the one that moved. Walking covers the container built by
// infra/docker/backend (which COPYs them to /app, found at depth 0), the repo
// root, and any package depth a `go test` runs from.
func migrationsDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("could not determine the working directory: %w", err)
	}
	for depth := 0; depth <= migrationSearchDepth; depth++ {
		candidate := filepath.Join(dir, "migrations", "postgres")
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir { // filesystem root
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("could not find the migrations/postgres directory above %q", mustGetwd())
}

// migrationSearchDepth bounds the walk. The deepest real caller is a package
// test six levels under the repo root; eight leaves room to move without
// walking the whole filesystem on a machine where the directory is missing.
const migrationSearchDepth = 8

func migrationFiles(dirPath string) ([]string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read migrations directory %s: %w", dirPath, err)
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	// Lexical order is the order they must run in: the filenames are zero-padded
	// to three digits precisely so this holds past 999.
	sort.Strings(files)
	return files, nil
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	return wd
}

// ErrSchemaBehind reports that the database is missing migrations this build
// expects. Exported so bootstrap can distinguish "the schema is behind" from
// "the database is unreachable" in what it tells the operator.
var ErrSchemaBehind = errors.New("database schema is behind the build")
