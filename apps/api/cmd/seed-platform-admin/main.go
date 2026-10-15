// Command seed-platform-admin creates an administrator for the internal admin
// portal (ADR-020) and prints their one-time password. There is deliberately no
// sign-up route: the first administrator, and every one after, is made here by
// someone with access to the server.
//
//	seed-platform-admin -email you@breno.ng -name "Your Name" -role operator
//
// Connection: MIGRATION_DATABASE_URL, else the usual DB_* variables. The new
// administrator must change the password, then enrol an authenticator app, at
// their first sign-in.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/platformadmin"
)

func main() {
	email := flag.String("email", "", "the administrator's email address (required)")
	name := flag.String("name", "", "their name")
	role := flag.String("role", platformadmin.RoleViewer, "viewer (read-only) or operator (can also suspend workspaces and grant coins)")
	flag.Parse()
	if *email == "" {
		fmt.Fprintln(os.Stderr, "usage: seed-platform-admin -email you@breno.ng [-name ...] [-role viewer|operator]")
		os.Exit(2)
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := postgres.NewClientWithDSN(ctx, dsn(), log)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not connect to Postgres:", err)
		os.Exit(1)
	}
	defer client.Close()

	svc := platformadmin.NewService(client.Pool, nil, nil, log)
	_, pw, err := svc.CreateAdmin(ctx, *email, *name, *role)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not create the administrator:", err)
		os.Exit(1)
	}
	fmt.Printf("Created %s (%s).\nOne-time password (shown once): %s\nThey must change it, then set up an authenticator app, at first sign-in.\n", *email, *role, pw)
}

func dsn() string {
	if v := os.Getenv("MIGRATION_DATABASE_URL"); v != "" {
		return v
	}
	get := func(k, d string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return d
	}
	u := url.URL{
		Scheme: "postgres", User: url.UserPassword(get("DB_USER", "postgres"), get("DB_PASSWORD", "postgres")),
		Host: get("DB_HOST", "localhost") + ":" + get("DB_PORT", "5432"), Path: get("DB_NAME", "company_brain_dev"),
		RawQuery: "sslmode=" + get("DB_SSLMODE", "disable"),
	}
	return u.String()
}
