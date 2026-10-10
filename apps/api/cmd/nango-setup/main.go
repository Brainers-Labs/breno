// Command nango-setup registers Breno's core integrations (ADR-015) in Nango
// from the developer-app credentials in the environment. It is idempotent:
// run it after changing credentials and each integration is created or
// updated. Integrations whose credentials aren't set yet are skipped; a
// half-configured one is an error. Secrets are never printed.
//
//	infra/docker/nango/setup-integrations.sh   # locally, reads that .env
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/connector/nango"
)

func main() {
	os.Exit(run(os.Getenv, os.ReadFile, os.Stdout))
}

func run(getenv func(string) string, readFile func(string) ([]byte, error), out *os.File) int {
	server := getenv("NANGO_SERVER_URL")
	key := getenv("NANGO_SECRET_KEY")
	if key == "" {
		key = getenv("NANGO_SECRET_KEY_DEV")
	}
	client := nango.New(server, key)
	if client == nil {
		fmt.Fprintln(out, "NANGO_SERVER_URL and NANGO_SECRET_KEY must be set")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	failed := false
	for _, item := range nango.Plan(getenv, readFile) {
		ci := item.Integration
		switch item.Status {
		case nango.PlanNotSet:
			fmt.Fprintf(out, "  skip   %-16s set %s\n", ci.Key, strings.Join(item.Missing, ", "))
			continue
		case nango.PlanIncomplete:
			failed = true
			if item.Err != nil {
				fmt.Fprintf(out, "  ERROR  %-16s %v\n", ci.Key, item.Err)
			} else {
				fmt.Fprintf(out, "  ERROR  %-16s missing %s\n", ci.Key, strings.Join(item.Missing, ", "))
			}
			continue
		}
		created, err := client.UpsertIntegration(ctx, *item.Spec)
		if err != nil {
			failed = true
			// Only the status and code: the body could echo what was sent.
			var apiErr *nango.APIError
			if errors.As(err, &apiErr) {
				err = apiErr
			}
			fmt.Fprintf(out, "  ERROR  %-16s %v\n", ci.Key, err)
			continue
		}
		verb := "update"
		if created {
			verb = "create"
		}
		fmt.Fprintf(out, "  %-6s %-16s %s\n", verb, ci.Key, ci.DisplayName)
	}
	if failed {
		return 1
	}
	return 0
}
