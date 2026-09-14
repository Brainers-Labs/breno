package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func RunMigrations(client *Client, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Create schema_migrations audit log table
	setupTable := `
	CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(255) PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := client.Pool.Exec(ctx, setupTable); err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	// 2. Identify migration SQL files directory path (support container /app and local dev routes)
	candidatePaths := []string{
		"/app/migrations/postgres",
		"migrations/postgres",
		"../../migrations/postgres",
		"../migrations/postgres",
		"../../../migrations/postgres",
	}
	dirPath := ""
	for _, p := range candidatePaths {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			dirPath = p
			break
		}
	}
	if dirPath == "" {
		dirPath = "../../migrations/postgres"
	}

	files, err := os.ReadDir(dirPath)
	if err != nil {
		return fmt.Errorf("failed to read migrations directory %s: %w", dirPath, err)
	}

	var migrationFiles []string
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".sql") {
			migrationFiles = append(migrationFiles, file.Name())
		}
	}
	sort.Strings(migrationFiles)

	// 3. Fetch already executed migrations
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

	// 4. Run unapplied migrations sequentially
	for _, filename := range migrationFiles {
		if applied[filename] {
			continue
		}

		log.Info("Applying PostgreSQL database migration", slog.String("file", filename))
		filePath := filepath.Join(dirPath, filename)
		content, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", filename, err)
		}

		tx, err := client.Pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("failed to begin transaction for %s: %w", filename, err)
		}

		// Run SQL script queries
		if _, err := tx.Exec(ctx, string(content)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration failure running script %s: %w", filename, err)
		}

		// Record completion audit row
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
