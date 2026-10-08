package integrations

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/providers"

	"github.com/google/uuid"
)

// Reconnecting an expired connection re-authorizes the SAME Nango
// connection, and the reconcile that follows updates the same Breno row:
// same id, sync settings kept, back to Connected, still attributed to whoever
// connected it — no second row.
func TestReconnectKeepsTheSameConnection(t *testing.T) {
	svc, f, st, a := setup()
	ctx := context.Background()
	conns, _ := svc.Reconcile(ctx, a)
	row := conns[0]
	if _, err := svc.SetSync(ctx, a, row.ID, SyncInput{Policy: "EveryDay", Config: map[string]any{"channels": "C1"}}); err != nil {
		t.Fatalf("set sync: %v", err)
	}
	live := &f.live[a.OrgID.String()][0]
	live.Errors = []any{map[string]any{"type": "auth"}} // the refresh failed
	if conns, _ = svc.Reconcile(ctx, a); conns[0].State != "Expired" {
		t.Fatalf("state %s", conns[0].State)
	}

	member := a
	member.Role = "member"
	if _, err := svc.Reconnect(ctx, member, row.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member reconnect err = %v", err)
	}
	sess, err := svc.Reconnect(ctx, a, row.ID)
	if err != nil || sess.Token != "rtok" || sess.ConnectionID != row.ID {
		t.Fatalf("reconnect %+v %v", sess, err)
	}
	if len(f.reconnects) != 1 || f.reconnects[0] != "slack/c1" || len(f.sessions) != 0 {
		t.Fatalf("must re-authorize the existing connection, not open a new one: reconnects=%v sessions=%d", f.reconnects, len(f.sessions))
	}

	live.Errors = nil // the user signed in again; Nango kept connection c1
	conns, err = svc.Reconcile(ctx, a)
	if err != nil || len(conns) != 1 || len(st.rows) != 1 {
		t.Fatalf("reconnect must not add a row: %d rows, %v", len(st.rows), err)
	}
	got := conns[0]
	if got.ID != row.ID || got.State != "Connected" || got.ConnectedBy == nil || *got.ConnectedBy != a.UserID {
		t.Fatalf("row after reconnect %+v", got)
	}
	if got.Sync == nil || got.Sync.Policy != "EveryDay" {
		t.Fatalf("sync settings lost: %+v", got.Sync)
	}

	// A connection Nango no longer has can't be re-authorized.
	f.live[a.OrgID.String()] = nil
	_, _ = svc.Reconcile(ctx, a)
	if _, err := svc.Reconnect(ctx, a, row.ID); !errors.Is(err, ErrReconnectUnavailable) {
		t.Fatalf("reconnect of a removed connection err = %v", err)
	}
	if _, err := svc.Reconnect(ctx, a, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id err = %v", err)
	}
}

// Every Nango provider mapped to a native syncer really ingests through the
// proxy (the derivation is checked against the providers' honesty tests),
// and everything else in the catalog says it only connects.
func TestCapabilityIsDerivedFromSyncImplementations(t *testing.T) {
	for key, native := range syncProviders {
		c := Capability(key)
		p := providers.New(native)
		if p == nil {
			t.Fatalf("%s maps to unknown native provider %s", key, native)
		}
		if !c.Connects || !c.Ingests || len(c.IngestKinds) == 0 || strings.Join(c.IngestKinds, ",") != strings.Join(domain.ProxyCapability(p).IngestKinds, ",") {
			t.Errorf("%s → %s: capability %+v", key, native, c)
		}
	}
	for _, key := range []string{"google-calendar", "hubspot", "confluence", "salesforce", "zoom"} {
		if c := Capability(key); !c.Connects || c.Ingests || len(c.IngestKinds) != 0 || c.DeletionSync {
			t.Errorf("%s should connect only: %+v", key, c)
		}
	}
	if Capability("github-pat").IngestKinds[0] != "documents" || Capability("slack").IngestKinds[0] != "messages" {
		t.Errorf("kinds: github %v slack %v", Capability("github-pat").IngestKinds, Capability("slack").IngestKinds)
	}
}

func query(t *testing.T, raw string) CatalogQuery {
	t.Helper()
	q, err := catalogQuery(httptest.NewRequest("GET", "/providers?"+raw, nil))
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return q
}

// The catalog is searched, filtered and paged on the server.
func TestCatalogSearchFilterAndPagination(t *testing.T) {
	svc, _, _, a := setup()
	ctx := context.Background()
	_, _ = svc.Reconcile(ctx, a) // slack connected

	all, err := svc.Providers(ctx, a.OrgID, CatalogQuery{})
	if err != nil || all.Total < 1000 || len(all.Providers) != all.Total || all.TotalAll != all.Total || all.NextOffset != nil {
		t.Fatalf("whole catalog: total=%d page=%d next=%v err=%v", all.Total, len(all.Providers), all.NextOffset, err)
	}

	// Pages walk the whole catalog in order without gaps or repeats.
	seen := map[string]bool{}
	off, pages := 0, 0
	for {
		pg, _ := svc.Providers(ctx, a.OrgID, query(t, "limit=100&offset="+itoa(off)))
		if len(pg.Providers) > 100 || pg.Total != all.Total {
			t.Fatalf("page at %d: %d items, total %d", off, len(pg.Providers), pg.Total)
		}
		for i, p := range pg.Providers {
			if seen[p.Key] || p.Key != all.Providers[off+i].Key {
				t.Fatalf("page at %d: %s out of order or repeated", off, p.Key)
			}
			seen[p.Key] = true
		}
		pages++
		if pg.NextOffset == nil {
			break
		}
		off = *pg.NextOffset
	}
	if len(seen) != all.Total || pages != (all.Total+99)/100 {
		t.Fatalf("pagination covered %d of %d in %d pages", len(seen), all.Total, pages)
	}

	// Search is case-insensitive over name, key and category.
	res, _ := svc.Providers(ctx, a.OrgID, query(t, "q=GOOGLE%20drive"))
	if res.Total < 1 || res.Providers[0].Key != "google-drive" || !res.Providers[0].Ingests {
		t.Fatalf("search: %+v", res.Providers)
	}

	// "Brings knowledge in": only providers whose sync really ingests.
	ing, _ := svc.Providers(ctx, a.OrgID, query(t, "ingests=true"))
	if ing.Total != all.IngestsCount || ing.Total != len(syncProviders) {
		t.Fatalf("ingests filter: %d, catalog count %d, mapped %d", ing.Total, all.IngestsCount, len(syncProviders))
	}
	for _, p := range ing.Providers {
		if _, ok := syncProviders[p.Key]; !ok || !p.Ingests || !p.Connects {
			t.Fatalf("%s claims to ingest", p.Key)
		}
	}
	notIng, _ := svc.Providers(ctx, a.OrgID, query(t, "ingests=false&limit=5"))
	if notIng.Total != all.Total-ing.Total || len(notIng.Providers) != 5 || notIng.Providers[0].Ingests {
		t.Fatalf("connects-only filter: %d", notIng.Total)
	}

	// Category and status filters combine with search.
	conn, _ := svc.Providers(ctx, a.OrgID, query(t, "status=connected"))
	if conn.Total != 1 || conn.Providers[0].Key != "slack" || conn.Providers[0].ConnectionID == "" {
		t.Fatalf("status filter: %+v", conn.Providers)
	}
	crm, _ := svc.Providers(ctx, a.OrgID, query(t, "category=CRM&q=hub"))
	for _, p := range crm.Providers {
		if p.Category != "CRM" {
			t.Fatalf("category filter returned %s (%s)", p.Key, p.Category)
		}
	}
	if crm.Total == 0 {
		t.Fatal("expected a CRM match for hub")
	}
	pop, _ := svc.Providers(ctx, a.OrgID, query(t, "popular=true"))
	if pop.Total == 0 || pop.Total == all.Total {
		t.Fatalf("popular filter: %d", pop.Total)
	}
	none, _ := svc.Providers(ctx, a.OrgID, query(t, "q=zzzz-no-such-app&offset=40"))
	if none.Total != 0 || len(none.Providers) != 0 || none.NextOffset != nil {
		t.Fatalf("no match: %+v", none)
	}

	for _, bad := range []string{"limit=-1", "limit=500", "offset=x", "status=weird", "ingests=maybe"} {
		if _, err := catalogQuery(httptest.NewRequest("GET", "/providers?"+bad, nil)); err == nil {
			t.Errorf("%s should be rejected", bad)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
