package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/storage"
	"company-brain/api/internal/infrastructure/storage/local"
	memInfra "company-brain/api/internal/intelligence/memory/infrastructure"
	dochttp "company-brain/api/internal/interfaces/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// exportStack is the v2 export service over the read-access seed: the real
// document/evidence/entity/relationship repositories, the real memory store
// and object storage in a temp dir. Using the real repositories (not stubs) is
// the point — the read rule lives in SQL, so a stub would test nothing.
type exportStack struct {
	*readAccessFixture
	svc   *portability.Service
	store storage.Storage
}

func newExportStack(t *testing.T) *exportStack {
	t.Helper()
	f := seedReadAccess(t)
	c := f.client
	svc := portability.NewService(c,
		postgres.NewDocumentRepository(c),
		postgres.NewEvidenceRepository(c),
		postgres.NewAIEntityRepository(c),
		postgres.NewAIRelationshipRepository(c),
		postgres.NewAIAnalysisResultRepository(c),
		&fakeIngestor{})
	store := local.NewLocalStorage(t.TempDir())
	svc.SetArchiveDeps(memInfra.NewPostgresMemoryRepository(f.pool), store)
	return &exportStack{readAccessFixture: f, svc: svc, store: store}
}

func (s *exportStack) collect(t *testing.T, user uuid.UUID, scope string) *portability.Snapshot {
	t.Helper()
	snap, err := s.svc.Collect(context.Background(), s.caller(user), portability.CollectOptions{Scope: scope})
	if err != nil {
		t.Fatalf("collect %s as %s: %v", scope, s.name(user), err)
	}
	return snap
}

// itemSet is the exported item ids.
func itemSet(snap *portability.Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, it := range snap.Bundle.Items {
		out[it.ID] = true
	}
	return out
}

// members writes the snapshot as an archive and returns path -> contents, so a
// test can make claims about the bytes a caller would actually receive.
func members(t *testing.T, snap *portability.Snapshot) map[string]string {
	t.Helper()
	var buf bytes.Buffer
	if err := portability.WriteArchive(context.Background(), &buf, snap); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return unzip(t, buf.Bytes())
}

func unzip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	out := map[string]string{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatalf("open %s: %v", zf.Name, err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", zf.Name, err)
		}
		out[zf.Name] = string(body)
	}
	return out
}

// allText concatenates every archive member, which is what a caller who simply
// unzips the archive and greps it would see.
func allText(m map[string]string) string {
	var b strings.Builder
	for name, body := range m {
		b.WriteString(name)
		b.WriteString("\n")
		b.WriteString(body)
		b.WriteString("\n")
	}
	return b.String()
}

// TestExportJobs_ScopeHonoursTheReadRule: a personal export is the caller's own
// items; a workspace export is everything the caller may read, and nothing
// more. Confidential (label grant), restricted (space membership) and private
// (owner only) are the three ways an item is withheld, and all three must hold
// in the archive bytes, not only in the manifest.
func TestExportJobs_ScopeHonoursTheReadRule(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture

	// marker -> the document that carries it.
	markerDoc := map[string]string{
		markNormal: f.docNormal.String(),
		markConf:   f.docConf.String(),
		markSpace:  f.docS.String(),
		markPriv:   f.docPriv.String(),
	}

	for _, tc := range []struct {
		user uuid.UUID
		want map[string]bool
	}{
		// plain: no label grant, not in the restricted space, owns nothing.
		{f.plain, map[string]bool{f.docNormal.String(): true}},
		// granted: label grant + space member + owns the private item.
		{f.granted, map[string]bool{
			f.docNormal.String(): true, f.docConf.String(): true,
			f.docS.String(): true, f.docPriv.String(): true,
		}},
		// admin: role-level label grant + space member, but the private item
		// belongs to `granted` alone.
		{f.admin, map[string]bool{
			f.docNormal.String(): true, f.docConf.String(): true, f.docS.String(): true,
		}},
	} {
		snap := s.collect(t, tc.user, portability.ScopeWorkspace)
		got := itemSet(snap)
		for id, want := range tc.want {
			if got[id] != want {
				t.Errorf("workspace scope: doc %s present=%v for %s, want %v", id, got[id], s.name(tc.user), want)
			}
		}
		if len(got) != len(tc.want) {
			t.Errorf("workspace scope for %s exported %d items, want %d (%v)", s.name(tc.user), len(got), len(tc.want), got)
		}

		// The same rule in the bytes: a withheld item's text must not be in
		// the archive at all.
		text := allText(members(t, snap))
		for marker, doc := range markerDoc {
			if strings.Contains(text, marker) != tc.want[doc] {
				t.Errorf("workspace scope: marker %s present=%v for %s, want %v",
					marker, strings.Contains(text, marker), s.name(tc.user), tc.want[doc])
			}
		}
	}

	// Personal scope is the caller's own items — created_by = caller — with the
	// read rule still applied on top. Only `granted` created anything.
	snap := s.collect(t, f.granted, portability.ScopePersonal)
	if got := itemSet(snap); len(got) != 1 || !got[f.docPriv.String()] {
		t.Errorf("personal scope for granted = %v, want only the private item they created", got)
	}
	if text := allText(members(t, snap)); !strings.Contains(text, markPriv) {
		t.Errorf("personal export of granted is missing their own item's text")
	}
	if snap.Bundle.Scope != portability.ScopePersonal {
		t.Errorf("manifest scope = %q, want %q", snap.Bundle.Scope, portability.ScopePersonal)
	}

	// A member who created nothing has no personal knowledge to export, and the
	// answer is "nothing", not an empty archive.
	if _, err := s.svc.Collect(context.Background(), s.caller(f.plain), portability.CollectOptions{Scope: portability.ScopePersonal}); !errors.Is(err, portability.ErrNothingToExport) {
		t.Errorf("personal export of a member who created nothing: err=%v, want ErrNothingToExport", err)
	}

	// A workspace export for each member names its scope and exports as them.
	ws := s.collect(t, f.admin, portability.ScopeWorkspace)
	if ws.Bundle.Scope != portability.ScopeWorkspace || ws.Bundle.ExportedBy.ID != f.admin.String() {
		t.Errorf("workspace manifest = scope %q, exported_by %q; want workspace/%s",
			ws.Bundle.Scope, ws.Bundle.ExportedBy.ID, f.admin)
	}
	built := members(t, ws)
	for _, name := range []string{portability.BundleName, portability.ChecksumsName} {
		if _, ok := built[name]; !ok {
			t.Errorf("workspace archive is missing %s", name)
		}
	}
	if len(ws.Bundle.Files) == 0 {
		t.Errorf("workspace manifest lists no files; checksums.sha256 requires them")
	}
	verifyChecksums(t, built)
}

// TestExportJobs_MemberCannotCreateWorkspaceExport: only an owner or admin may
// start a whole-workspace export job. A member is refused — through the
// service and, because that is how the caller meets it, as a 403.
func TestExportJobs_MemberCannotCreateWorkspaceExport(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	for _, u := range []uuid.UUID{f.plain, f.granted} {
		if _, err := s.svc.EnqueueExport(ctx, f.caller(u), portability.ExportOptions{Scope: portability.ScopeWorkspace}); !errors.Is(err, portability.ErrNotWorkspaceManager) {
			t.Errorf("workspace export as %s: err=%v, want ErrNotWorkspaceManager", f.name(u), err)
		}
	}

	h := dochttp.NewPortabilityHandler(s.svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/exports", strings.NewReader(`{"scope":"workspace"}`)).WithContext(f.httpCtx(f.plain))
	rec := httptest.NewRecorder()
	h.CreateExport(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member workspace export over HTTP: status %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// An admin may, and the job starts life queued.
	job, err := s.svc.EnqueueExport(ctx, f.caller(f.admin), portability.ExportOptions{Scope: portability.ScopeWorkspace})
	if err != nil {
		t.Fatalf("admin workspace export: %v", err)
	}
	if job.Scope != portability.ScopeWorkspace || job.Status != portability.ExportQueued {
		t.Errorf("admin job = scope %q status %q, want workspace/queued", job.Scope, job.Status)
	}

	// Account data is the caller's own, so it can never ride on a workspace
	// export.
	if _, err := s.svc.EnqueueExport(ctx, f.caller(f.admin), portability.ExportOptions{
		Scope: portability.ScopeWorkspace, IncludeAccount: true,
	}); err == nil {
		t.Errorf("account data on a workspace export was accepted")
	}

	// Personal exports are open to any member — that is the product promise.
	if _, err := s.svc.EnqueueExport(ctx, f.caller(f.plain), portability.ExportOptions{Scope: portability.ScopePersonal}); err != nil {
		t.Errorf("member personal export: %v", err)
	}
}

// TestExportJobs_Lifecycle runs a job end to end: a worker claims it, streams
// the archive to storage, and the caller can download bytes that hash to what
// the row claims. Another member cannot even confirm the job exists.
func TestExportJobs_Lifecycle(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	job, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	go s.svc.RunExportWorkers(ctx, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := waitForExport(t, s.svc, f.caller(f.granted), job.ID, portability.ExportCompleted, 30*time.Second)

	if done.ItemCount != 1 {
		t.Errorf("completed job exported %d items, want 1 (granted's own item)", done.ItemCount)
	}
	if done.Bytes <= 0 || done.SHA256 == "" {
		t.Fatalf("completed job has no archive: bytes=%d sha256=%q", done.Bytes, done.SHA256)
	}
	if done.ExpiresAt == nil {
		t.Errorf("completed job has no download window (expires_at is NULL)")
	}

	rc, got, err := s.svc.OpenExportArchive(ctx, f.caller(f.granted), job.ID)
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	raw, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}

	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != got.SHA256 {
		t.Errorf("archive sha256 = %s, row claims %s", hex.EncodeToString(sum[:]), got.SHA256)
	}
	if int64(len(raw)) != got.Bytes {
		t.Errorf("archive is %d bytes, row claims %d", len(raw), got.Bytes)
	}

	m := unzip(t, raw)
	if !strings.Contains(m[portability.BundleName], portability.SchemaV2) {
		t.Errorf("%s does not carry the v2 schema: %s", portability.BundleName, m[portability.BundleName])
	}
	if !strings.Contains(allText(m), markPriv) {
		t.Errorf("the archive of granted's own item does not contain its text")
	}
	verifyChecksums(t, m)

	// The read rule for who may open a personal archive: only its requester.
	for _, u := range []uuid.UUID{f.plain, f.admin} {
		if _, _, err := s.svc.OpenExportArchive(ctx, f.caller(u), job.ID); !errors.Is(err, portability.ErrExportGone) {
			t.Errorf("opening granted's personal export as %s: err=%v, want ErrExportGone", f.name(u), err)
		}
	}

	// Cancelling a finished job withdraws the archive and marks the row expired
	// — the export did happen, and the caller can ask for another.
	if err := s.svc.CancelExport(ctx, f.caller(f.granted), job.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	after, err := s.svc.GetExport(ctx, f.caller(f.granted), job.ID)
	if err != nil {
		t.Fatalf("get after cancel: %v", err)
	}
	if after.Status != portability.ExportExpired {
		t.Errorf("cancelled completed job status = %q, want expired", after.Status)
	}
	if _, _, err := s.svc.OpenExportArchive(ctx, f.caller(f.granted), job.ID); !errors.Is(err, portability.ErrExportNotReady) {
		t.Errorf("archive still downloadable after cancel: err=%v", err)
	}
}

// TestExportJobs_LeaseExpiryAndReaper: a worker that dies mid-export stops
// renewing its lease; the reaper returns the job to the queue, and once
// attempts are exhausted it fails rather than loops forever.
func TestExportJobs_LeaseExpiryAndReaper(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	job, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	mustExec(t, context.Background(), f.pool, `UPDATE export_jobs
		SET status='running', attempts=1, started_at=CURRENT_TIMESTAMP,
		    lease_expires_at=CURRENT_TIMESTAMP - INTERVAL '1 minute'
		WHERE id=$1`, job.ID)

	n, err := s.svc.ReapExports(ctx)
	if err != nil {
		t.Fatalf("reap: %v", err)
	}
	if n < 1 {
		t.Fatalf("reaper returned %d, want at least the one lapsed job", n)
	}
	got, err := s.svc.GetExport(ctx, f.caller(f.granted), job.ID)
	if err != nil {
		t.Fatalf("get after reap: %v", err)
	}
	if got.Status != portability.ExportQueued {
		t.Errorf("reaped job status = %q, want queued", got.Status)
	}

	// Attempts exhausted: the reaper fails the job instead of re-queueing it.
	mustExec(t, context.Background(), f.pool, `UPDATE export_jobs
		SET status='running', attempts=max_attempts,
		    lease_expires_at=CURRENT_TIMESTAMP - INTERVAL '1 minute'
		WHERE id=$1`, job.ID)
	if _, err := s.svc.ReapExports(ctx); err != nil {
		t.Fatalf("reap (exhausted): %v", err)
	}
	got, err = s.svc.GetExport(ctx, f.caller(f.granted), job.ID)
	if err != nil {
		t.Fatalf("get after exhausted reap: %v", err)
	}
	if got.Status != portability.ExportFailed {
		t.Errorf("exhausted job status = %q, want failed", got.Status)
	}

	// A live lease is left alone.
	live, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal})
	if err != nil {
		t.Fatalf("enqueue (live): %v", err)
	}
	mustExec(t, context.Background(), f.pool, `UPDATE export_jobs
		SET status='running', attempts=1,
		    lease_expires_at=CURRENT_TIMESTAMP + INTERVAL '1 minute'
		WHERE id=$1`, live.ID)
	if _, err := s.svc.ReapExports(ctx); err != nil {
		t.Fatalf("reap (live): %v", err)
	}
	got, err = s.svc.GetExport(ctx, f.caller(f.granted), live.ID)
	if err != nil {
		t.Fatalf("get (live): %v", err)
	}
	if got.Status != portability.ExportRunning {
		t.Errorf("job with a live lease was reaped: status %q, want running", got.Status)
	}
}

// TestExportJobs_ExpirySweep: past its window an archive is deleted from
// storage and the job marked expired, so a copy of the workspace does not live
// in object storage forever.
func TestExportJobs_ExpirySweep(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	job, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	path := "exports/" + f.org.String() + "/" + job.ID + ".zip"
	if _, err := s.store.Save(ctx, path, strings.NewReader("archive-bytes")); err != nil {
		t.Fatalf("seed archive: %v", err)
	}
	mustExec(t, context.Background(), f.pool, `UPDATE export_jobs
		SET status='completed', storage_path=$2, sha256='deadbeef', bytes=13, item_count=1,
		    finished_at=CURRENT_TIMESTAMP, expires_at=CURRENT_TIMESTAMP - INTERVAL '1 hour'
		WHERE id=$1`, job.ID, path)

	// Inside the window it is still downloadable; the sweep is what removes it.
	if _, _, err := s.svc.OpenExportArchive(ctx, f.caller(f.granted), job.ID); err != nil {
		t.Fatalf("archive should open before the sweep: %v", err)
	}

	n, err := s.svc.SweepExportArchives(ctx)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if n < 1 {
		t.Fatalf("sweep returned %d, want at least the overdue archive", n)
	}

	got, err := s.svc.GetExport(ctx, f.caller(f.granted), job.ID)
	if err != nil {
		t.Fatalf("get after sweep: %v", err)
	}
	if got.Status != portability.ExportExpired {
		t.Errorf("swept job status = %q, want expired", got.Status)
	}
	if got.SHA256 != "" {
		t.Errorf("swept job still claims a digest: %q", got.SHA256)
	}
	if ok, err := s.store.Exists(ctx, path); err != nil || ok {
		t.Errorf("archive object survived the sweep: exists=%v err=%v", ok, err)
	}
	if _, _, err := s.svc.OpenExportArchive(ctx, f.caller(f.granted), job.ID); !errors.Is(err, portability.ErrExportNotReady) {
		t.Errorf("swept archive still opens: err=%v", err)
	}
}

// TestExportJobs_Limits: the concurrent ceiling is what stops a loop of
// exports from pinning every worker.
func TestExportJobs_Limits(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal}); err != nil {
			t.Fatalf("enqueue %d: %v", i+1, err)
		}
	}
	if _, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal}); !errors.Is(err, portability.ErrTooManyExports) {
		t.Errorf("fourth concurrent export: err=%v, want ErrTooManyExports", err)
	}
	// The ceiling is per user: another member is unaffected.
	if _, err := s.svc.EnqueueExport(ctx, f.caller(f.plain), portability.ExportOptions{Scope: portability.ScopePersonal}); err != nil {
		t.Errorf("another member's export was refused: %v", err)
	}
}

// TestExportJobs_DownloadIsAudited: a download is a GET, which the route's
// audit middleware skips, so taking a copy out of the workspace is only in the
// audit trail if the handler writes it.
func TestExportJobs_DownloadIsAudited(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	job, err := s.svc.EnqueueExport(ctx, f.caller(f.granted), portability.ExportOptions{Scope: portability.ScopePersonal})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	sum := sha256.Sum256([]byte("archive-bytes"))
	path := "exports/" + f.org.String() + "/" + job.ID + ".zip"
	if _, err := s.store.Save(ctx, path, strings.NewReader("archive-bytes")); err != nil {
		t.Fatalf("seed archive: %v", err)
	}
	mustExec(t, context.Background(), f.pool, `UPDATE export_jobs
		SET status='completed', storage_path=$2, sha256=$3, bytes=13, item_count=1,
		    finished_at=CURRENT_TIMESTAMP, expires_at=CURRENT_TIMESTAMP + INTERVAL '7 days'
		WHERE id=$1`, job.ID, path, hex.EncodeToString(sum[:]))

	h := dochttp.NewPortabilityHandler(s.svc)
	audit := &recordingAudit{}
	h.SetAudit(audit)

	download := func(user uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/exports/"+job.ID+"/download", nil).
			WithContext(f.httpCtx(user))
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", job.ID)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
		rec := httptest.NewRecorder()
		h.DownloadExport(rec, req)
		return rec
	}

	rec := download(f.granted)
	if rec.Code != http.StatusOK {
		t.Fatalf("download status %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "archive-bytes" {
		t.Errorf("download body = %q, want the stored archive", rec.Body.String())
	}
	if got := rec.Header().Get("X-Export-SHA256"); got != hex.EncodeToString(sum[:]) {
		t.Errorf("X-Export-SHA256 = %q, want %q", got, hex.EncodeToString(sum[:]))
	}

	audit.mu.Lock()
	logged := strings.Join(audit.actions, "\n")
	audit.mu.Unlock()
	if !strings.Contains(logged, "export:download") {
		t.Errorf("download was not audit-logged: %v", audit.actions)
	}

	// Another member's download is a 404 — a job id must not be confirmable —
	// and nothing is audited as a download by them.
	before := len(audit.actions)
	if rec := download(f.admin); rec.Code != http.StatusNotFound {
		t.Errorf("download of another member's job: status %d, want 404", rec.Code)
	}
	if len(audit.actions) != before {
		t.Errorf("a refused download was audit-logged as a download: %v", audit.actions[before:])
	}
}

// TestExportJobs_UnknownJobIsNotFoundNotForbidden: an id that is not the
// caller's, or not a job at all, has one answer.
func TestExportJobs_UnknownJobIsNotFoundNotForbidden(t *testing.T) {
	s := newExportStack(t)
	f := s.readAccessFixture
	ctx := context.Background()

	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		if _, err := s.svc.GetExport(ctx, f.caller(f.granted), id); !errors.Is(err, portability.ErrExportGone) {
			t.Errorf("GetExport(%q): err=%v, want ErrExportGone", id, err)
		}
		if err := s.svc.CancelExport(ctx, f.caller(f.granted), id); !errors.Is(err, portability.ErrExportGone) {
			t.Errorf("CancelExport(%q): err=%v, want ErrExportGone", id, err)
		}
	}
}

// verifyChecksums recomputes every member's sha256 and compares it with
// checksums.sha256 — the manifest's own integrity claim.
func verifyChecksums(t *testing.T, m map[string]string) {
	t.Helper()
	raw, ok := m[portability.ChecksumsName]
	if !ok {
		t.Fatalf("archive has no %s", portability.ChecksumsName)
	}
	listed := 0
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("malformed checksum line %q", line)
		}
		want, path := fields[0], fields[1]
		body, ok := m[path]
		if !ok {
			t.Errorf("checksums.sha256 lists %q, which is not in the archive", path)
			continue
		}
		got := sha256.Sum256([]byte(body))
		if hex.EncodeToString(got[:]) != want {
			t.Errorf("%s: sha256 = %s, checksums.sha256 says %s", path, hex.EncodeToString(got[:]), want)
		}
		listed++
	}
	if listed != len(m)-1 {
		t.Errorf("checksums.sha256 covers %d members, archive has %d besides itself", listed, len(m)-1)
	}
}

// waitForExport polls until the job reaches want, then returns it.
func waitForExport(t *testing.T, svc *portability.Service, caller access.Caller, id, want string, within time.Duration) *portability.ExportJob {
	t.Helper()
	deadline := time.Now().Add(within)
	var last string
	for time.Now().Before(deadline) {
		job, err := svc.GetExport(context.Background(), caller, id)
		if err != nil {
			t.Fatalf("get export: %v", err)
		}
		last = job.Status
		switch job.Status {
		case want:
			return job
		case portability.ExportFailed:
			t.Fatalf("export failed: %s", job.Error)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("export %s did not reach %q within %s (last status %q)", id, want, within, last)
	return nil
}
