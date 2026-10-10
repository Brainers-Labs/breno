package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/application/lifecycle"
	"company-brain/api/internal/application/provenance"
	"company-brain/api/internal/application/services"
	connApp "company-brain/api/internal/connector/application"
	connDomain "company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connIface "company-brain/api/internal/connector/interfaces"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/metering"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeItem is one item in the fake source.
type fakeItem struct {
	title, content, author, url string
	updated                     time.Time
}

// fakeSource is a connector provider over an in-memory source. Only what
// the sync engine calls is implemented (the embedded interface is nil).
type fakeSource struct {
	connDomain.ConnectorProvider
	mu      sync.Mutex
	items   map[string]fakeItem
	deleted []string // tombstones reported on the next run
	listing string   // "complete" | "partial" (some live ids missing) | "fail" (the run fails)
}

func (f *fakeSource) Manifest() connDomain.ConnectorManifest {
	return connDomain.ConnectorManifest{ProviderName: "fakesrc", DisplayName: "Fake Source", Implemented: true}
}
func (f *fakeSource) Capabilities() connDomain.ConnectorCapabilities {
	return connDomain.ConnectorCapabilities{IngestKinds: []string{"documents"}, DeletionSync: true}
}
func (f *fakeSource) Initialize(context.Context, *connDomain.ConnectorConfiguration) error {
	return nil
}
func (f *fakeSource) Authenticate(context.Context, *connDomain.ConnectorCredential) error { return nil }

func (f *fakeSource) SyncDocuments(context.Context, *connDomain.SyncCheckpoint) (*connDomain.SyncResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listing == "fail" {
		// Not retried by the engine: the run fails at once.
		return nil, fmt.Errorf("source unavailable: %w", connDomain.ErrNotImplemented)
	}
	res := &connDomain.SyncResult{ObjectType: "documents", Deleted: f.deleted}
	f.deleted = nil
	ids := make([]string, 0, len(f.items))
	for id := range f.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for i, id := range ids {
		it := f.items[id]
		if f.listing == "partial" && i == 0 {
			continue // a page that never arrived
		}
		res.Documents = append(res.Documents, &connDomain.CanonicalDocument{
			ExternalID: id, Title: it.title, Content: it.content, SourceURL: it.url, Author: it.author,
			CreatedAt: it.updated.Add(-time.Hour), UpdatedAt: it.updated,
		})
		res.ListedIDs = append(res.ListedIDs, id)
	}
	res.ListingComplete = f.listing == "complete"
	res.ItemsTotal = len(res.Documents)
	return res, nil
}

type syncFixture struct {
	pool   *pgxpool.Pool
	org    uuid.UUID
	owner  uuid.UUID
	src    *fakeSource
	repo   *connInfra.PostgresConnectorRepository
	queue  *connInfra.PGQueue
	engine *connApp.SyncEngine
	store  *provenance.Store
	ingest *services.DocumentIngestionService
	client *postgres.Client
}

func seedSourceSync(t *testing.T) *syncFixture {
	t.Helper()
	pool := testPool(t)
	f := &syncFixture{pool: pool, org: uuid.New(), owner: uuid.New(), client: &postgres.Client{Pool: pool},
		src: &fakeSource{items: map[string]fakeItem{}, listing: "complete"}}
	t.Cleanup(func() {
		c := orgScope(f.org)
		_, _ = pool.Exec(c, `DELETE FROM documents WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM connectors WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(c, `DELETE FROM audit_logs WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organization_members WHERE org_id = $1`, f.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, f.org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, f.owner)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Source Sync Org')`, f.org)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1, $2, 'Owner', 'active')`, f.owner, f.owner.String()+"@example.test")
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, f.org, f.owner)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.repo = connInfra.NewPostgresConnectorRepository(pool)
	reg := connApp.NewConnectorRegistry()
	reg.RegisterFactory(func() connDomain.ConnectorProvider { return f.src })
	f.engine = connApp.NewSyncEngine(reg, f.repo, connApp.NewEventBus(), log)
	f.queue = connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	f.engine.SetQueue(f.queue)
	f.ingest = newIngestionForTest(t, pool)
	sink := services.NewConnectorContentSink(f.ingest)
	f.store = provenance.NewStore(f.client)
	sink.SetProvenanceStore(f.store)
	f.engine.SetContentSink(sink)
	return f
}

// connector creates a native connection to the fake source.
func (f *syncFixture) connector(t *testing.T, name string) string {
	t.Helper()
	id := uuid.New()
	mustExec(t, context.Background(), f.pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, enabled, created_by)
		VALUES ($1, $2, $3, 'fakesrc', 'Connected', TRUE, $4)`, id, f.org, name, f.owner)
	if err := f.repo.SaveCredential(context.Background(), &connDomain.ConnectorCredential{
		ConnectorID: id.String(), OrgID: f.org.String(), AuthType: "token", EncryptedPayload: []byte(`{"token":"t"}`), CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	return id.String()
}

func (f *syncFixture) sync(t *testing.T, connID string) *connDomain.SyncJob {
	t.Helper()
	job, err := f.engine.TriggerSync(context.Background(), f.org.String(), connID)
	if err != nil {
		t.Fatal(err)
	}
	return drainJob(t, f.queue, f.engine, job.ID)
}

type syncedDoc struct {
	ID, Title, Hash, URL, Author, Provider, ObjType, SourceType, CreatedBy, SyncState, Reason string
	SourceUpdated, Synced                                                                     *time.Time
	Trashed                                                                                   bool
}

func (f *syncFixture) doc(t *testing.T, connID, extID string) *syncedDoc {
	t.Helper()
	var d syncedDoc
	err := f.pool.QueryRow(orgScope(f.org), `
		SELECT id::text, title, content_hash, COALESCE(source_url,''), COALESCE(source_author,''), COALESCE(source_provider,''),
		       COALESCE(source_object_type,''), COALESCE(source_type,''), COALESCE(created_by::text,''), COALESCE(sync_state,''),
		       COALESCE(deletion_reason,''), source_updated_at, source_synced_at, deleted_at IS NOT NULL
		FROM documents WHERE org_id = $1 AND connection_id = $2 AND external_id = $3
		ORDER BY deleted_at IS NOT NULL, deleted_at DESC LIMIT 1`, f.org, connID, extID).
		Scan(&d.ID, &d.Title, &d.Hash, &d.URL, &d.Author, &d.Provider, &d.ObjType, &d.SourceType, &d.CreatedBy, &d.SyncState,
			&d.Reason, &d.SourceUpdated, &d.Synced, &d.Trashed)
	if err != nil {
		t.Fatalf("load %s: %v", extID, err)
	}
	return &d
}

func (f *syncFixture) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(orgScope(f.org), q, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// M5: every synced item is traceable to its source and stays in step with
// it — edits update the same item (versioned, re-indexed), unchanged items
// are only touched, deletions move it to the trash, and partial or failed
// listings never trash anything.
func TestSourceSync_ProvenanceUpdatesAndDeletes(t *testing.T) {
	f := seedSourceSync(t)
	ctx := orgScope(f.org)
	conn := f.connector(t, "Team Drive")
	t0 := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	f.src.items = map[string]fakeItem{
		"a": {title: "Pricing policy", content: "Policy B starts July 1.", author: "Maya", url: "https://src.example/a", updated: t0},
		"b": {title: "Runbook", content: "Same words in two files.", author: "Ben", url: "https://src.example/b", updated: t0},
		"c": {title: "Runbook", content: "Same words in two files.", author: "Ana", url: "https://src.example/b", updated: t0},
	}

	// 1. First sync: every item, with full provenance.
	if j := f.sync(t, conn); j.State != connDomain.SyncJobCompleted {
		t.Fatalf("first sync %+v", j)
	}
	a := f.doc(t, conn, "a")
	if a.Title != "Pricing policy" || a.URL != "https://src.example/a" || a.Author != "Maya" || a.Provider != "fakesrc" ||
		a.ObjType != "documents" || a.SourceType != "connector" || a.CreatedBy != f.owner.String() || a.SyncState != "synced" ||
		a.SourceUpdated == nil || !a.SourceUpdated.Equal(t0) || a.Synced == nil {
		t.Fatalf("provenance %+v", a)
	}
	// Identical bytes at two different source items stay two items.
	if b, c := f.doc(t, conn, "b"), f.doc(t, conn, "c"); b.ID == c.ID || b.Hash != c.Hash {
		t.Fatalf("hash dedupe merged two source items: %s %s", b.ID, c.ID)
	}
	if n := f.count(t, `SELECT count(*) FROM documents WHERE org_id = $1 AND deleted_at IS NULL`, f.org); n != 3 {
		t.Fatalf("live items %d, want 3", n)
	}

	// 2. Edited at the source: same item, previous text kept as a version,
	// new text indexed, re-index queued, no duplicate.
	jobsBefore := f.count(t, `SELECT count(*) FROM processing_jobs WHERE doc_id = $1`, a.ID)
	t1 := t0.Add(24 * time.Hour)
	f.src.items["a"] = fakeItem{title: "Pricing policy", content: "Policy C starts August 1.", author: "Rae", url: "https://src.example/a", updated: t1}
	f.sync(t, conn)
	a2 := f.doc(t, conn, "a")
	if a2.ID != a.ID || a2.Hash == a.Hash || a2.Author != "Rae" || !a2.SourceUpdated.Equal(t1) {
		t.Fatalf("update in place: before %+v after %+v", a, a2)
	}
	if n := f.count(t, `SELECT count(*) FROM documents WHERE org_id = $1 AND deleted_at IS NULL`, f.org); n != 3 {
		t.Fatalf("an edit must not add an item: %d live", n)
	}
	var verText string
	if err := f.pool.QueryRow(ctx, `SELECT text FROM document_versions WHERE doc_id = $1 ORDER BY version DESC LIMIT 1`, a.ID).Scan(&verText); err != nil ||
		!strings.Contains(verText, "Policy B starts July 1.") {
		t.Fatalf("previous version %q %v", verText, err)
	}
	if text, err := f.ingest.ExtractedText(postgres.WithOrgID(ctx, f.org), a.ID); err != nil || !strings.Contains(text, "Policy C") {
		t.Fatalf("indexed text %q %v", text, err)
	}
	if n := f.count(t, `SELECT count(*) FROM processing_jobs WHERE doc_id = $1`, a.ID); n != jobsBefore+1 {
		t.Fatalf("re-index jobs %d, want %d", n, jobsBefore+1)
	}

	// 3. Unchanged: no new version, only the sync time moves.
	versions := f.count(t, `SELECT count(*) FROM document_versions WHERE doc_id = $1`, a.ID)
	f.sync(t, conn)
	a3 := f.doc(t, conn, "a")
	if a3.Hash != a2.Hash || f.count(t, `SELECT count(*) FROM document_versions WHERE doc_id = $1`, a.ID) != versions ||
		!a3.Synced.After(*a2.Synced) {
		t.Fatalf("unchanged re-sync: %+v (versions %d)", a3, versions)
	}

	// 4. Partial listing (item "a" missing from it) and a failed run trash nothing.
	f.src.listing = "partial"
	f.sync(t, conn)
	f.src.listing = "fail"
	if j := f.sync(t, conn); j.State != connDomain.SyncJobFailed || j.ErrorsByKind["documents"] == "" || j.Attempts != 1 {
		t.Fatalf("the failing run should report a failure (once: permanent errors aren't retried): %+v", j)
	}
	if n := f.count(t, `SELECT count(*) FROM documents WHERE org_id = $1 AND deleted_at IS NULL`, f.org); n != 3 {
		t.Fatalf("partial/failed listings trashed items: %d live", n)
	}

	// 5. Deleted at the source: a tombstone (c) and absence from a complete
	// listing (b) both move the item to the trash — restorable, no person
	// as deleter.
	f.src.listing = "complete"
	delete(f.src.items, "b")
	delete(f.src.items, "c")
	f.src.deleted = []string{"c"}
	f.sync(t, conn)
	for _, id := range []string{"b", "c"} {
		d := f.doc(t, conn, id)
		if !d.Trashed || d.Reason != provenance.ReasonSourceDeleted {
			t.Fatalf("%s deleted at source: %+v", id, d)
		}
	}
	if f.doc(t, conn, "a").Trashed {
		t.Fatal("a live item was trashed")
	}

	// A person restores b: it is kept as owned knowledge (detached), and a
	// later sync doesn't trash it again.
	b := f.doc(t, conn, "b")
	lc := lifecycle.NewService(f.client, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := lc.Restore(postgres.WithOrgID(ctx, f.org), f.org.String(), b.ID, f.owner.String()); err != nil {
		t.Fatal(err)
	}
	f.sync(t, conn)
	if d := f.doc(t, conn, "b"); d.Trashed || d.SyncState != provenance.StateDetached {
		t.Fatalf("restored item %+v", d)
	}
	// c is back at the source: the sync-trashed item returns (same id).
	cOld := f.doc(t, conn, "c")
	f.src.items["c"] = fakeItem{title: "Runbook", content: "Same words in two files.", author: "Ana", url: "https://src.example/b", updated: t1}
	f.sync(t, conn)
	if d := f.doc(t, conn, "c"); d.Trashed || d.ID != cOld.ID {
		t.Fatalf("source-restored item %+v (was %s)", d, cOld.ID)
	}

	// 6. Provenance surfaces on the document API and in citations.
	srcs, err := f.store.Lookup(ctx, f.org.String(), []string{a.ID})
	if err != nil {
		t.Fatal(err)
	}
	src := srcs[a.ID]
	if src.Provider != "fakesrc" || src.ConnectionName != "Team Drive" || src.ConnectionID != conn || src.URL != "https://src.example/a" ||
		src.Author != "Rae" || src.UpdatedAt == nil || !src.UpdatedAt.Equal(t1) || !src.Syncing {
		t.Fatalf("citation source %+v", src)
	}
	body := f.getDocument(t, a.ID)
	if !strings.Contains(body, `"source":{"provider":"fakesrc"`) || !strings.Contains(body, `"connection_name":"Team Drive"`) ||
		!strings.Contains(body, `"url":"https://src.example/a"`) || !strings.Contains(body, `"author":"Rae"`) {
		t.Fatalf("document API source: %s", body)
	}
}

func (f *syncFixture) getDocument(t *testing.T, id string) string {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := dochttp.NewDocumentHandler(f.ingest, postgres.NewDocumentRepository(f.client), postgres.NewProcessingJobRepository(f.client), metering.NewService(nil), log)
	h.SetProvenance(f.store)
	r := chi.NewRouter()
	r.Get("/documents/{id}", h.GetDocument)
	req := httptest.NewRequest(http.MethodGet, "/documents/"+id, nil)
	req = req.WithContext(types.ToContext(postgres.WithOrgID(req.Context(), f.org),
		&types.RequestContext{Identity: &types.Identity{UserID: f.owner, OrganizationID: f.org}}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET document: %d %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// Removing a connection keeps its items by default (owned knowledge,
// detached from the source) or trashes them when asked.
func TestSourceSync_ConnectorDeleteKeepItems(t *testing.T) {
	f := seedSourceSync(t)
	keep, drop := f.connector(t, "Keep"), f.connector(t, "Drop")
	f.src.items = map[string]fakeItem{"x": {title: "X", content: "x " + uuid.NewString(), url: "https://src.example/x", updated: time.Now()}}
	f.sync(t, keep)
	f.src.items = map[string]fakeItem{"y": {title: "Y", content: "y " + uuid.NewString(), url: "https://src.example/y", updated: time.Now()}}
	f.sync(t, drop)

	h := connIface.NewConnectorHandler(f.repo, f.engine, connApp.NewConnectorRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.SetConnectionItems(f.store)
	del := func(id, q string) (int, map[string]any) {
		r := chi.NewRouter()
		r.Delete("/connectors/{id}", h.DeleteConnector)
		req := httptest.NewRequest(http.MethodDelete, "/connectors/"+id+q, nil)
		req = req.WithContext(types.ToContext(postgres.WithOrgID(req.Context(), f.org), &types.RequestContext{Identity: &types.Identity{UserID: f.owner, OrganizationID: f.org}}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, _ := del(keep, "?keep_items=maybe"); code != http.StatusBadRequest {
		t.Fatalf("bad keep_items: %d", code)
	}
	if code, out := del(keep, ""); code != http.StatusOK || out["keep_items"] != true || out["items_kept"] != float64(1) {
		t.Fatalf("delete (default keep): %d %v", code, out)
	}
	if d := f.doc(t, keep, "x"); d.Trashed || d.SyncState != provenance.StateDetached {
		t.Fatalf("kept item %+v", d)
	}
	if code, out := del(drop, "?keep_items=false"); code != http.StatusOK || out["items_trashed"] != float64(1) {
		t.Fatalf("delete keep_items=false: %d %v", code, out)
	}
	if d := f.doc(t, drop, "y"); !d.Trashed || d.Reason != provenance.ReasonConnectionRemoved {
		t.Fatalf("trashed item %+v", d)
	}
	// Kept items still show where they came from (no longer syncing).
	srcs, _ := f.store.Lookup(context.Background(), f.org.String(), []string{f.doc(t, keep, "x").ID})
	for _, s := range srcs {
		if s.ConnectionName != "Keep" || s.URL != "https://src.example/x" || s.Syncing {
			t.Fatalf("kept item source %+v", s)
		}
	}
}
