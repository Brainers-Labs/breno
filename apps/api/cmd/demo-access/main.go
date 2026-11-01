// Command demo-access mints, lists and revokes demo access links: URLs that
// sign a visitor straight into one read-only (viewer) member of one workspace,
// with no login, a fixed number of times (migration 106).
//
//	demo-access mint -org <workspace-id> -label mentor -count 3 \
//	    -email-domain example.com -base-url https://app.example.com
//	demo-access list
//	demo-access revoke -label mentor-1
//
// mint prints each URL once. Only the token's hash is stored, so a lost URL
// can't be recovered: revoke it and mint another.
//
// Connection: MIGRATION_DATABASE_URL, else the usual DB_* variables.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// expiryString renders a link's expiry for the operator: "never" for the
// zero time (a link that expires only when its uses are spent or it is
// revoked), the timestamp otherwise.
func expiryString(t time.Time) string {
	if t.IsZero() {
		return "never (use-count only)"
	}
	return t.UTC().Format(time.RFC3339)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	switch cmd {
	case "mint":
		fs := flag.NewFlagSet("mint", flag.ExitOnError)
		org := fs.String("org", "", "workspace id (required)")
		label := fs.String("label", "", "label for the link, or the prefix when -count > 1 (required)")
		sandbox := fs.Bool("sandbox", false, "sandbox links: each use creates a fresh seeded workspace for the visitor, erased on logout (no -org/-email)")
		count := fs.Int("count", 1, "how many independent links to mint (label-1, label-2, ...)")
		email := fs.String("email", "", "existing viewer's email (with -count 1); created as a viewer if missing")
		domain := fs.String("email-domain", "", "with -count > 1: viewers <label>-N@<domain> are created")
		name := fs.String("name", "", "display name for a created viewer (default: the label)")
		maxUses := fs.Int("max-uses", platform.DemoDefaultMaxUses, "how many times each link works")
		ttl := fs.Duration("ttl", platform.DemoLinkNeverExpires, "how long each link stays valid (0 = never expires; expires-by-use only)")
		base := fs.String("base-url", "", "web app origin, e.g. https://app.example.com (required)")
		_ = fs.Parse(args)
		if *sandbox {
			if *label == "" || *base == "" || *count < 1 {
				fs.Usage()
				os.Exit(2)
			}
			if u, err := url.Parse(*base); err != nil || u.Scheme == "" || u.Host == "" {
				fmt.Fprintln(os.Stderr, "-base-url must be an origin like https://app.example.com")
				os.Exit(2)
			}
			svc := connect(ctx, log)
			for i := 1; i <= *count; i++ {
				l := *label
				if *count > 1 {
					l = fmt.Sprintf("%s-%d", *label, i)
				}
				token, link, err := svc.MintSandbox(ctx, l, *maxUses, *ttl)
				if err != nil {
					fail("couldn't mint "+l, err)
				}
				fmt.Printf("%s  (sandbox, %d uses, expires %s)\n%s/demo-access?token=%s\n\n",
					l, link.MaxUses, expiryString(link.ExpiresAt), strings.TrimRight(*base, "/"), token)
			}
			fmt.Fprintln(os.Stderr, "These URLs are shown once and are not stored. Each use builds a fresh demo workspace that is erased on logout.")
			return
		}
		orgID, err := uuid.Parse(*org)
		if err != nil || *label == "" || *base == "" || *count < 1 {
			fs.Usage()
			os.Exit(2)
		}
		if *count == 1 && *email == "" || *count > 1 && *domain == "" {
			fmt.Fprintln(os.Stderr, "give -email for one link, or -email-domain for several")
			os.Exit(2)
		}
		if u, err := url.Parse(*base); err != nil || u.Scheme == "" || u.Host == "" {
			fmt.Fprintln(os.Stderr, "-base-url must be an origin like https://app.example.com")
			os.Exit(2)
		}
		svc := connect(ctx, log)
		for i := 1; i <= *count; i++ {
			l, em := *label, *email
			if *count > 1 {
				l = fmt.Sprintf("%s-%d", *label, i)
				em = fmt.Sprintf("%s@%s", l, *domain)
			}
			nm := *name
			if nm == "" {
				nm = l
			}
			userID, err := svc.EnsureViewer(ctx, orgID, em, nm)
			if err != nil {
				fail("couldn't prepare the viewer for "+l, err)
			}
			token, link, err := svc.Mint(ctx, orgID, userID, l, *maxUses, *ttl)
			if err != nil {
				fail("couldn't mint "+l, err)
			}
			fmt.Printf("%s  (viewer %s, %d uses, expires %s)\n%s/demo-access?token=%s\n\n",
				l, em, link.MaxUses, expiryString(link.ExpiresAt), strings.TrimRight(*base, "/"), token)
		}
		fmt.Fprintln(os.Stderr, "These URLs are shown once and are not stored. Lost one: revoke it and mint another.")
	case "list":
		links, err := connect(ctx, log).List(ctx)
		if err != nil {
			fail("couldn't list links", err)
		}
		for _, l := range links {
			state := "active"
			if l.RevokedAt != nil {
				state = "revoked"
			} else if !l.ExpiresAt.IsZero() && time.Now().After(l.ExpiresAt) {
				state = "expired"
			} else if l.UsedCount >= l.MaxUses {
				state = "used up"
			}
			fmt.Printf("%s  %-16s %d/%d uses  expires %s  %s\n", l.ID, l.Label, l.UsedCount, l.MaxUses, expiryString(l.ExpiresAt), state)
		}
	case "revoke":
		fs := flag.NewFlagSet("revoke", flag.ExitOnError)
		label := fs.String("label", "", "label or id of the link to revoke (required)")
		_ = fs.Parse(args)
		if *label == "" {
			fs.Usage()
			os.Exit(2)
		}
		n, err := connect(ctx, log).Revoke(ctx, *label)
		if err != nil {
			fail("couldn't revoke", err)
		}
		fmt.Printf("revoked %d link(s) and signed out the sessions they opened\nSandbox workspaces opened through them are erased by the running API within 10 minutes.\n", n)
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: demo-access mint|list|revoke [flags]   (see the package comment)")
	os.Exit(2)
}

func fail(msg string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", msg, err)
	os.Exit(1)
}

func connect(ctx context.Context, log *slog.Logger) *platform.DemoAccessService {
	client, err := postgres.NewClientWithDSN(ctx, dsn(), log)
	if err != nil {
		fail("could not connect to Postgres", err)
	}
	return platform.NewDemoAccessService(client, nil)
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
