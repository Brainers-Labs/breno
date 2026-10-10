// Command migrate applies the Postgres migrations and exits.
//
// It exists because the API should not be the thing that changes the schema.
// Running migrations from API startup means every replica races to apply them,
// the migration runs as whatever role the API connects as (which in production
// must not have DDL), it happens during rollout rather than before it, and a
// migration that takes longer than the API's own boot timeout kills the
// deployment instead of just taking a while. This command is run as a
// pre-deploy step by a privileged role, takes an advisory lock so two runs
// cannot overlap, and exits non-zero on failure so the deploy stops before
// new code meets an old schema.
//
// Usage:
//
//	migrate            apply every pending migration
//	migrate status     list pending migrations, exit 1 if any (no changes)
//
// Connection: MIGRATION_DATABASE_URL if set, otherwise assembled from the
// usual DB_* variables. The separate variable is the point — the migration
// role has DDL and the API's role does not, so they are different credentials.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cmd := "apply"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 11*time.Minute)
	defer cancel()

	client, err := postgres.NewClientWithDSN(ctx, migrationDSN(), log)
	if err != nil {
		log.Error("could not connect to Postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer client.Close()

	switch cmd {
	case "apply":
		if err := postgres.RunMigrations(client, log); err != nil {
			log.Error("migration failed", slog.Any("error", err))
			os.Exit(1)
		}
	case "status":
		pending, err := postgres.PendingMigrations(ctx, client)
		if err != nil {
			log.Error("could not read the migration state", slog.Any("error", err))
			os.Exit(1)
		}
		if len(pending) == 0 {
			log.Info("schema is up to date")
			return
		}
		for _, name := range pending {
			log.Warn("pending migration", slog.String("file", name))
		}
		// Non-zero on pending, so a deploy step can gate on it without parsing
		// the output.
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q; use `apply` or `status`\n", cmd)
		os.Exit(2)
	}
}

// migrationDSN prefers an explicit migration credential and falls back to the
// DB_* variables, matching the DSN shape postgres.NewClient builds.
func migrationDSN() string {
	if dsn := os.Getenv("MIGRATION_DATABASE_URL"); dsn != "" {
		return dsn
	}
	port, err := strconv.Atoi(getenv("DB_PORT", "5432"))
	if err != nil {
		port = 5432
	}
	sslMode := getenv("DB_SSLMODE", "disable")
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		getenv("DB_USER", "postgres"),
		getenv("DB_PASSWORD", "postgres"),
		getenv("DB_HOST", "localhost"),
		port,
		getenv("DB_NAME", "company_brain_dev"),
		sslMode,
	)
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
