package integration

import (
	"testing"

	"company-brain/api/internal/application/knowledgeapi"
	"github.com/google/uuid"
)

// TestOverview_CountsFollowTheReadRule: the Home figures are computed under
// the shared read rule, so each member sees counts for what they can read and
// nothing more — a restricted-space item, a confidential item without a label
// grant and someone else's private item must not inflate (or leak through) a
// total. The numbers also have to agree with what the list endpoint returns,
// because that is the only way a user can check them.
func TestOverview_CountsFollowTheReadRule(t *testing.T) {
	f := seedReadAccess(t)
	sctx := orgScope(f.org)
	svc := knowledgeapi.New(f.client, nil, nil, nil, "")

	// Two more workspace-visible items: one failed, one still processing.
	mustExec(t, sctx, f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity) VALUES ($1,$2,'Broken','h5','','failed','internal')`, uuid.New(), f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity) VALUES ($1,$2,'Reading','h6','','processing','internal')`, uuid.New(), f.org)
	// An old item, outside the 30-day window: kept, but not "added" in it.
	mustExec(t, sctx, f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, source_type, created_at) VALUES ($1,$2,'Old upload','h8','','completed','internal','upload', now() - interval '40 days')`, uuid.New(), f.org)
	// A deleted item counts for nobody.
	mustExec(t, sctx, f.pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, sensitivity, deleted_at) VALUES ($1,$2,'Trashed','h7','','completed','internal', now())`, uuid.New(), f.org)

	// plain: Normal + Broken + Reading + Old. granted: all four seeded + the
	// three. admin: Normal, Confidential (role grant), Space (member) + the
	// three; the private item belongs to `granted`, so the admin cannot count it.
	want := map[string]struct{ total, processing, failed int }{
		"plain":   {4, 1, 1},
		"granted": {7, 1, 1},
		"admin":   {6, 1, 1},
	}
	users := map[string]uuid.UUID{"plain": f.plain, "granted": f.granted, "admin": f.admin}
	for name, u := range users {
		ov, err := svc.Overview(f.httpCtx(u), f.caller(u))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		w := want[name]
		if ov.Items.Total != w.total || ov.Items.Processing != w.processing || ov.Items.Failed != w.failed {
			t.Errorf("%s: items = %+v, want total=%d processing=%d failed=%d", name, ov.Items, w.total, w.processing, w.failed)
		}
		if ov.Items.AddedLast7Days != w.total-1 {
			t.Errorf("%s: added in 7 days = %d, want %d (all but the 40-day-old one)", name, ov.Items.AddedLast7Days, w.total-1)
		}

		// The charts must agree with the figures. Daily is 30 zero-filled
		// days; its running total ends at the headline total (the old item is
		// counted in the starting balance, not in any day); today's additions
		// are everything created today; the origins add up to the total.
		if len(ov.Daily) != 30 {
			t.Fatalf("%s: daily has %d points, want 30", name, len(ov.Daily))
		}
		last, added := ov.Daily[29], 0
		for i, d := range ov.Daily {
			added += d.Added
			if i > 0 && d.Total != ov.Daily[i-1].Total+d.Added {
				t.Errorf("%s: running total breaks at %s", name, d.Date)
			}
		}
		if last.Total != w.total || last.Added != w.total-1 || added != w.total-1 {
			t.Errorf("%s: daily last=%+v sum(added)=%d, want total=%d added=%d", name, last, added, w.total, w.total-1)
		}
		if ov.Daily[0].Total != 1 {
			t.Errorf("%s: window opens with %d kept, want only the 40-day-old item (1)", name, ov.Daily[0].Total)
		}
		originSum, sawUpload := 0, false
		for _, oc := range ov.Origins {
			originSum += oc.Count
			if oc.Key == "upload" && oc.Count == 1 {
				sawUpload = true
			}
		}
		if originSum != w.total || !sawUpload {
			t.Errorf("%s: origins %+v sum to %d (want %d) / upload seen=%v", name, ov.Origins, originSum, w.total, sawUpload)
		}

		// The total must equal what the list returns for the same caller.
		page, err := svc.ListDocuments(f.httpCtx(u), f.caller(u), knowledgeapi.Filters{}, 100, 0)
		if err != nil {
			t.Fatalf("%s list: %v", name, err)
		}
		if len(page.Documents) != ov.Items.Total {
			t.Errorf("%s: overview total %d disagrees with list %d", name, ov.Items.Total, len(page.Documents))
		}
		if len(ov.Recent) == 0 || len(ov.Recent) > 5 {
			t.Errorf("%s: recent = %d items, want 1..5", name, len(ov.Recent))
		}
		for _, r := range ov.Recent {
			if r.Title == "Private Title" && u != f.granted {
				t.Errorf("%s: recent leaks the private item", name)
			}
			if r.Title == "Trashed" {
				t.Errorf("%s: recent shows a trashed item", name)
			}
		}
	}
}

// TestOverview_SourcesAndExport: sources that are failing are named with a
// reason; healthy and disabled ones are not flagged; the last export is the
// caller's own, never another member's.
func TestOverview_SourcesAndExport(t *testing.T) {
	f := seedReadAccess(t)
	sctx := orgScope(f.org)
	svc := knowledgeapi.New(f.client, nil, nil, nil, "")

	ok, bad, off, expired := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	mustExec(t, sctx, f.pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled, last_sync_at) VALUES ($1,$2,'Drive','google_drive','Healthy',true, now() - interval '1 hour')`, ok, f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled, last_sync_at) VALUES ($1,$2,'Slack','slack','Healthy',true, now() - interval '3 hours')`, bad, f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled) VALUES ($1,$2,'Linear','linear','Disabled',false)`, off, f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled) VALUES ($1,$2,'Notion','notion','Expired',true)`, expired, f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO sync_jobs (id, connector_id, org_id, state, created_at, finished_at) VALUES ($1,$2,$3,'Completed', now() - interval '1 hour', now() - interval '1 hour')`, uuid.New(), ok, f.org)
	mustExec(t, sctx, f.pool, `INSERT INTO sync_jobs (id, connector_id, org_id, state, created_at, finished_at) VALUES ($1,$2,$3,'Failed', now() - interval '3 hours', now() - interval '3 hours')`, uuid.New(), bad, f.org)

	// `granted` has finished an export; `plain` has not (but admin has one).
	mustExec(t, sctx, f.pool, `INSERT INTO export_jobs (org_id, requested_by, scope, status, item_count, finished_at, expires_at) VALUES ($1,$2,'personal','completed', 4, now() - interval '2 days', now() + interval '5 days')`, f.org, f.granted)
	mustExec(t, sctx, f.pool, `INSERT INTO export_jobs (org_id, requested_by, scope, status, item_count, finished_at, expires_at) VALUES ($1,$2,'workspace','expired', 9, now() - interval '30 days', now() - interval '23 days')`, f.org, f.admin)

	ov, err := svc.Overview(f.httpCtx(f.granted), f.caller(f.granted))
	if err != nil {
		t.Fatal(err)
	}
	if ov.Sources.Total != 4 {
		t.Errorf("sources total = %d, want 4", ov.Sources.Total)
	}
	flagged := map[string]string{}
	for _, a := range ov.Sources.Attention {
		flagged[a.Name] = a.Reason
	}
	if len(flagged) != 2 || flagged["Slack"] == "" || flagged["Notion"] == "" {
		t.Errorf("attention = %v, want exactly Slack (failed sync) and Notion (expired)", flagged)
	}
	if ov.Sources.NeedAttention != 2 {
		t.Errorf("need_attention = %d, want 2", ov.Sources.NeedAttention)
	}
	if ov.Sources.LastSyncAt == nil {
		t.Fatal("last sync missing")
	}
	if ov.LastExport == nil || ov.LastExport.ItemCount != 4 || !ov.LastExport.Downloadable || ov.LastExport.Scope != "personal" {
		t.Errorf("granted last export = %+v, want their own 4-item downloadable export", ov.LastExport)
	}

	// The admin's expired archive is theirs; it is reported as not downloadable.
	adm, err := svc.Overview(f.httpCtx(f.admin), f.caller(f.admin))
	if err != nil {
		t.Fatal(err)
	}
	if adm.LastExport == nil || adm.LastExport.Downloadable || adm.LastExport.ItemCount != 9 {
		t.Errorf("admin last export = %+v, want their expired 9-item export", adm.LastExport)
	}

	// A member with no export of their own sees none — not someone else's.
	pl, err := svc.Overview(f.httpCtx(f.plain), f.caller(f.plain))
	if err != nil {
		t.Fatal(err)
	}
	if pl.LastExport != nil {
		t.Errorf("plain sees an export that is not theirs: %+v", pl.LastExport)
	}
}
