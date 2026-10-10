// Command reseal moves stored credentials onto the current
// credential-encryption key.
//
// Rotation without this command is not a rotation: adding a new key to
// CREDENTIAL_ENCRYPTION_KEYS makes new writes use it, but every existing
// provider key, AI account key, business-brain key, connector credential and
// two-factor secret is still sealed with the old one — so the old key cannot be
// removed, and a key that cannot be removed is the key you were trying to get
// rid of. This walks them all and re-seals them.
//
// The order of operations for a rotation:
//
//  1. add the new key ahead of the old one:
//     CREDENTIAL_ENCRYPTION_KEYS="2:<new>,1:<old>"
//  2. run this command until it reports no failures
//  3. only then drop the old key: CREDENTIAL_ENCRYPTION_KEYS="2:<new>"
//
// Step 2 in a dry run first is worth the minute: it lists the values no key in
// the ring opens — rows sealed with a key some earlier deployment had and this
// one does not — while the old key is still available to do something about.
// It exits non-zero on any failure, so it can be wired into CI or a Job that
// must go green before the old key is dropped.
//
// Usage:
//
//	reseal [-dry-run] [-timeout 30m]
//
// Connection: RESEAL_DATABASE_URL if set, otherwise the usual DB_* variables.
// The role needs SELECT and UPDATE on the credential tables and nothing else;
// the API's own role (brainers_app) is enough. Row-level security applies, so
// the walk enumerates workspaces and adopts each one's context before reading
// its rows.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"company-brain/api/internal/credentialrotation"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/security"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	dryRun := flag.Bool("dry-run", false, "report what would be re-sealed without writing")
	timeout := flag.Duration("timeout", 30*time.Minute, "overall deadline for the walk")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	cipher, err := security.NewCipherFromEnv()
	if err != nil {
		log.Error("no credential encryption key is configured, so there is nothing to re-seal with", slog.Any("error", err))
		os.Exit(1)
	}
	log.Info("credential keyring loaded",
		slog.Int("current_key_version", int(cipher.CurrentVersion())),
		slog.Bool("dry_run", *dryRun))

	client, err := postgres.NewScopedClientWithDSN(ctx, resealDSN(), log)
	if err != nil {
		log.Error("could not connect to Postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer client.Close()

	res, err := credentialrotation.Reseal(ctx, client.Pool, cipher, *dryRun)
	if err != nil {
		log.Error("re-seal failed", slog.Any("error", err))
		for _, line := range res.Summary() {
			log.Info(line)
		}
		os.Exit(1)
	}

	for _, line := range res.Summary() {
		log.Info(line)
	}
	failures := res.FailedTotal()
	if failures > 0 {
		for _, f := range res.Failures() {
			log.Error("could not open a stored value", slog.Any("error", f))
		}
		// Non-zero, and deliberately so: a rotation with values still sealed
		// under a key this deployment does not hold is a rotation that is not
		// finished, and the operator's next step — dropping the old key —
		// would make them unreadable.
		log.Error("some values could not be re-sealed; do NOT remove the old key",
			slog.Int("failed", failures), slog.Int("re_sealed", res.ResealedTotal()))
		os.Exit(1)
	}
	log.Info("every stored credential is on the current key",
		slog.Int("re_sealed", res.ResealedTotal()), slog.Bool("dry_run", *dryRun))
}

// resealDSN prefers an explicit maintenance DSN and falls back to the DB_*
// variables, matching the DSN shape postgres.NewClient builds. Unlike the
// migrator this does not reach for a privileged role: re-sealing is reading and
// writing rows the application owns, and doing it as the application's own role
// is both sufficient and the thing least likely to mangle them.
func resealDSN() string {
	if dsn := os.Getenv("RESEAL_DATABASE_URL"); dsn != "" {
		return dsn
	}
	port, err := strconv.Atoi(getenv("DB_PORT", "5432"))
	if err != nil {
		port = 5432
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		getenv("DB_USER", "postgres"),
		getenv("DB_PASSWORD", "postgres"),
		getenv("DB_HOST", "localhost"),
		port,
		getenv("DB_NAME", "company_brain_dev"),
		getenv("DB_SSLMODE", "disable"),
	)
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
