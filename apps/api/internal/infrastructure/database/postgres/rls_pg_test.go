package postgres

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// rlsExempt are the tables that have a tenant column and deliberately have no
// row-level security policy, each with the reason it cannot have one. The
// migration that adds the policies (100_rls_everywhere.sql) carries the same
// list and the same reasoning; the test is what keeps the two honest, because a
// comment does not fail a build.
//
// Removing an entry here without adding the policy fails the test, and so does
// adding a policy without removing the entry: the list is checked in both
// directions so it cannot rot into a list of tables that were exempt once.
var rlsExempt = map[string]string{
	// Global work queues: a row is claimed by whichever replica is free, so the
	// claim statement must see every workspace's rows. The worker adopts the
	// org the row names before it touches anything else.
	"sync_jobs":               "claimed across workspaces by any replica (092)",
	"processing_jobs":         "claimed across workspaces (jobClaim/jobReap)",
	"import_jobs":             "claimed across workspaces (claimJob)",
	"export_jobs":             "claimed across workspaces (claimExport)",
	"scheduled_notifications": "due-time scheduler across workspaces (DeliverDue)",
	"event_outbox":            "outbox dispatcher polls with no tenant",
	"event_dlq":               "dead-letter writes come from context.Background()",
	// Lookups that run before the tenant is known — or that are the tenant
	// lookup itself, which no policy keyed on the tenant can answer.
	"connectors":               "queue due-query and webhook route join",
	"connector_webhook_routes": "external key -> owning workspace (the designed cross-tenant read)",
	"organization_members":     "resolved by auth middleware before the request org is set",
	"org_invitations":          "accepted by token / handle, pre-tenant",
	"mfa_challenges":           "looked up by token mid-login",
	"oauth_grants":             "refresh flow is unauthenticated and pre-tenant",
	"mcp_access_tokens":        "looked up by token hash before the tenant is known",
	"whatsapp_links":           "inbound webhook keyed by phone number",
	"zoom_accounts":            "Zoom webhook keyed by account id",
	"artifact_share_links":     "public share token -> the artifact's workspace",
	"demo_access_links":        "demo link token hash -> workspace and viewer, before any session (106)",
	"demo_sandboxes":           "registry of disposable demo workspaces; swept and wiped with no tenant in scope (107)",
	// Billing: the payment provider's webhook carries no session.
	"coin_wallets": "autotopup enumerates every wallet",
	"coin_ledger":  "purchases recorded from the Stripe/Paystack webhook path",
	// A global flag is a row with org_id IS NULL, which a policy keyed on the
	// current org would hide from everyone.
	"feature_flags": "org_id IS NULL means global, and every workspace reads it",
}

// rlsTenantColumns is the set of columns that make a table tenant-scoped. Any
// of them being present is enough to demand a policy or an exemption.
const rlsTenantColumns = `('org_id', 'workspace_id', 'tenant_id')`

// TestRLSCoversEveryTenantTable enumerates the catalog and fails if a table
// that carries a tenant column has neither row-level security nor a documented
// exemption. It is the difference between "we added RLS to the tables we knew
// about in October" and "no table can hold tenant rows without a policy or a
// reason" — the failure mode it prevents is a new feature shipping a table
// whose rows every workspace can read.
func TestRLSCoversEveryTenantTable(t *testing.T) {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_PG_DSN is required in CI; the RLS integration test must not skip silently")
		}
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity,
		       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		  AND EXISTS (
		      SELECT 1 FROM information_schema.columns col
		      WHERE col.table_schema = 'public' AND col.table_name = c.relname
		        AND col.column_name IN `+rlsTenantColumns+`
		  )
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("enumerate tenant tables: %v", err)
	}
	defer rows.Close()

	type state struct {
		rls      bool
		forced   bool
		policies int
	}
	found := map[string]state{}
	for rows.Next() {
		var name string
		var s state
		if err := rows.Scan(&name, &s.rls, &s.forced, &s.policies); err != nil {
			t.Fatalf("scan: %v", err)
		}
		found[name] = s
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("enumerate tenant tables: %v", err)
	}
	if len(found) == 0 {
		t.Fatal("no tenant tables found — the catalog query is wrong, not the schema")
	}

	var uncovered, stale []string
	for name, s := range found {
		// Test scaffolding, and the one table that is *meant* to have a tenant
		// column and no policy: workspacesecurity's purge test builds it to stand
		// in for the mistake migration 097 prevents, and asserts the purge
		// reports the row it could not reach. `go test ./...` runs packages
		// concurrently, so this package can be enumerating the catalog while that
		// one has the table up; the prefix keeps the two from colliding.
		if strings.HasPrefix(name, "zz_") {
			continue
		}
		reason, exempt := rlsExempt[name]
		switch {
		case exempt && (s.rls || s.forced || s.policies > 0):
			stale = append(stale, name+" (exempt: "+reason+")")
		case !exempt && !(s.rls && s.forced && s.policies > 0):
			uncovered = append(uncovered, name)
		}
	}
	// The other direction: an allowlist entry for a table that no longer
	// exists, or never had a tenant column, is a reason nobody can act on.
	for name, reason := range rlsExempt {
		if _, ok := found[name]; !ok {
			stale = append(stale, name+" (listed as exempt: "+reason+"; no such tenant table)")
		}
	}
	sort.Strings(uncovered)
	sort.Strings(stale)

	if len(uncovered) > 0 {
		t.Errorf("these tables hold tenant rows with no row-level security:\n  %s\n"+
			"Add the policy in a migration, or add the table to rlsExempt with the reason it cannot have one.",
			joinLines(uncovered))
	}
	if len(stale) > 0 {
		t.Errorf("these tables are listed as RLS-exempt but are not what the allowlist says:\n  %s\n"+
			"Drop the entry when the table gains a policy, moves, or is gone.", joinLines(stale))
	}
}

func joinLines(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += "\n  "
		}
		out += x
	}
	return out
}
