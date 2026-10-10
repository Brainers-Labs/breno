package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/application/collections"
	"company-brain/api/internal/application/importer"
	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage"
	"company-brain/api/internal/infrastructure/storage/local"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	memInfra "company-brain/api/internal/intelligence/memory/infrastructure"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Phase 7B's acceptance criterion, against a live database.
//
// Export workspace A as its admin, import the archive into an empty workspace
// B, and assert that what arrived is what left: the same items, with the same
// titles, tags, labels, timestamps and versions; the original file's bytes
// byte-for-byte; the same collections; the same memory and decisions. Then
// import the same archive a second time and assert that nothing new appears —
// a re-import is an update, not a second copy.
//
// The real ingestion pipeline is used rather than a stub, because the
// content-hash dedupe that would otherwise mask a broken identity lives inside
// it: with a fake ingestor this test would only ever exercise the
// imported_from path, which is the thing under test pretending to be tested.

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// roundTripFixture is two workspaces and a user who belongs to both — the
// person moving their knowledge, which is the case the feature exists for.
type roundTripFixture struct {
	pool   *pgxpool.Pool
	client *postgres.Client
	store  storage.Storage

	orgA, orgB       uuid.UUID
	author, migrator uuid.UUID

	noteA, fileA   uuid.UUID
	spaceA, spaceB uuid.UUID
	collA          uuid.UUID

	noteText string
	fileText string
	fileBlob []byte

	noteCreated time.Time
	noteUpdated time.Time
}

// The seeded instants are whole seconds: a timestamp that survives the archive's
// RFC3339 round trip unchanged is what makes "timestamps are equal" a claim
// about preservation rather than about precision.
var (
	rtCreated = time.Date(2025, 3, 4, 10, 20, 30, 0, time.UTC)
	rtUpdated = time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)
	rtDecided = time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)
)

func seedRoundTrip(t *testing.T) *roundTripFixture {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	f := &roundTripFixture{
		pool: pool, client: &postgres.Client{Pool: pool},
		orgA: uuid.New(), orgB: uuid.New(),
		author: uuid.New(), migrator: uuid.New(),
		noteA: uuid.New(), fileA: uuid.New(),
		spaceA: uuid.New(), spaceB: uuid.New(), collA: uuid.New(),
		noteText:    "The quarterly review is due on the fourteenth.",
		fileText:    "Launch memo: the release moves to the ninth.",
		fileBlob:    []byte("Launch memo: the release moves to the ninth.\nSecond line.\n"),
		noteCreated: rtCreated,
		noteUpdated: rtUpdated,
	}
	f.store = local.NewLocalStorage(t.TempDir())

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = ANY($1)`, []uuid.UUID{f.orgA, f.orgB})
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{f.author, f.migrator})
	})

	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Source Workspace'),($2,'Target Workspace')`, f.orgA, f.orgB)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES
		($1,$2,'Author','active'),($3,$4,'Migrator','active')`,
		f.author, "rt-author-"+f.author.String()[:8]+"@example.com",
		f.migrator, "rt-migrator-"+f.migrator.String()[:8]+"@example.com")

	// `author` administers A (so a workspace export is theirs to take) and is a
	// plain member of B — which is what makes the attribution round trip:
	// stamping resolves the archive's author email to a member of B, and this
	// is the only way that can be the same person.
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES
		($1,$3,'admin'),($2,$3,'member'),($2,$4,'admin')`, f.orgA, f.orgB, f.author, f.migrator)

	// The same space on both sides, open, so a space reference can survive.
	// Each row belongs to its own workspace, so each is seeded under that
	// workspace's scope — one statement cannot carry two tenants.
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES
		($1,$2,'engineering','Engineering','open',$3)`, f.spaceA, f.orgA, f.author)
	mustExec(t, orgScope(f.orgB), pool, `INSERT INTO knowledge_spaces (id, org_id, slug, name, visibility, created_by) VALUES
		($1,$2,'engineering','Engineering','open',$3)`, f.spaceB, f.orgB, f.migrator)

	// A note with tags, a space and history, and a file-backed item whose bytes
	// must come out byte-identical on the other side.
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO documents
		(id, org_id, title, content_hash, storage_path, status, sensitivity, tags,
		 created_by, space_id, created_at, updated_at)
		VALUES ($1,$2,'Quarterly review','rt-note-hash','','completed','internal','{planning,q1}',
		        $3,$4,$5,$6)`,
		f.noteA, f.orgA, f.author, f.spaceA, f.noteCreated, f.noteUpdated)
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO documents
		(id, org_id, title, content_hash, storage_path, status, sensitivity, tags,
		 created_by, created_at, updated_at, original_filename, mime_type, size_bytes)
		VALUES ($1,$2,'Launch memo','rt-file-hash',$3,'completed','internal','{launch}',
		        $4,$5,$6,'memo.txt','text/plain',$7)`,
		f.fileA, f.orgA, "uploads/rt/"+f.fileA.String()+"/memo.txt",
		f.author, f.noteCreated, f.noteUpdated, int64(len(f.fileBlob)))

	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO evidence (doc_id, extracted_text, confidence_score) VALUES
		($1,$3,0.9),($2,$4,0.9)`, f.noteA, f.fileA, f.noteText, f.fileText)

	// A superseded revision, so history is part of what must survive.
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO document_versions (org_id, doc_id, version, text, edited_by, created_at)
		VALUES ($1,$2,1,'The quarterly review was moved to the twenty-first.',$3,$4)`,
		f.orgA, f.noteA, f.author, rtCreated)

	// The author's own folder. Collections are per user, so this is what a
	// workspace export carries from them and what the import must recreate
	// for the person doing the importing.
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO collections (id, org_id, user_id, name) VALUES ($1,$2,$3,'Reviews')`,
		f.collA, f.orgA, f.author)
	mustExec(t, orgScope(f.orgA), pool, `INSERT INTO collection_documents (collection_id, doc_id) VALUES ($1,$2)`, f.collA, f.noteA)

	if _, err := f.store.Save(ctx, "uploads/rt/"+f.fileA.String()+"/memo.txt", bytes.NewReader(f.fileBlob)); err != nil {
		t.Fatalf("seed the original file: %v", err)
	}

	// Memory and decisions: the workspace-level knowledge that has to cross too.
	mem := memInfra.NewPostgresMemoryRepository(pool)
	for _, rec := range []struct {
		layer memDomain.MemoryLayer
		key   string
		value string
	}{
		{memDomain.LayerLongTerm, "review-cadence", `"quarterly"`},
		{memDomain.LayerWorking, "release-window", `"the ninth"`},
	} {
		if err := mem.SaveRecord(ctx, &memDomain.MemoryRecord{
			ID: uuid.New(), OrgID: f.orgA, WorkspaceID: f.orgA,
			Layer: rec.layer, Key: rec.key, Value: []byte(rec.value),
			Scope: memDomain.ScopeWorkspace, Category: memDomain.CategoryWhatIKnow,
			Source: "test", Status: memDomain.StatusObserved, Confidence: 1,
			CreatedAt: rtCreated, UpdatedAt: rtUpdated,
			Provenance: memDomain.Provenance{CreatedBy: f.author},
		}); err != nil {
			t.Fatalf("seed memory %q: %v", rec.key, err)
		}
	}
	if err := mem.SaveDecision(ctx, &memDomain.DecisionMemory{
		ID: uuid.New(), OrgID: f.orgA, DecisionName: "Move the release to the ninth",
		Status: "active", DecidedAt: rtDecided, DecidedBy: f.author,
		Rationale: "The vendor slipped a week.", EvidenceRefs: []string{f.noteA.String()},
		SourceType: "user", CreatedAt: rtDecided, UpdatedAt: rtDecided,
	}); err != nil {
		t.Fatalf("seed decision: %v", err)
	}
	return f
}

// caller is the HTTP-shaped identity for a member of one workspace.
func (f *roundTripFixture) caller(org, user uuid.UUID, role string) access.Caller {
	return access.Caller{
		OrgID:   org.String(),
		UserID:  user.String(),
		RoleIDs: access.RoleStrings(access.MembershipRoleIDs(role, false)),
	}
}

func newRoundTripExporter(t *testing.T, f *roundTripFixture) *portability.Service {
	t.Helper()
	svc := portability.NewService(f.client,
		postgres.NewDocumentRepository(f.client),
		postgres.NewEvidenceRepository(f.client),
		postgres.NewAIEntityRepository(f.client),
		postgres.NewAIRelationshipRepository(f.client),
		postgres.NewAIAnalysisResultRepository(f.client),
		&fakeIngestor{})
	svc.SetArchiveDeps(memInfra.NewPostgresMemoryRepository(f.pool), f.store)
	return svc
}

func newRoundTripImporter(t *testing.T, f *roundTripFixture) *importer.Service {
	t.Helper()
	reg := extractor.NewRegistry()
	reg.Register(extractor.NewTextExtractor())
	ingest := services.NewDocumentIngestionService(
		postgres.NewDocumentRepository(f.client),
		postgres.NewEvidenceRepository(f.client),
		services.NewProcessingJobService(postgres.NewProcessingJobRepository(f.client)),
		reg,
		f.store,
		security.NewNoOpScanner(),
		discardLog(),
	)
	return importer.NewService(f.client, ingest,
		postgres.NewDocumentRepository(f.client),
		collections.NewService(f.client),
		memInfra.NewPostgresMemoryRepository(f.pool),
		f.store)
}

// exportedDoc is one document as the assertions need it.
type exportedDoc struct {
	id          string
	title       string
	tags        []string
	sensitivity string
	createdAt   time.Time
	updatedAt   time.Time
	createdBy   *string
	spaceID     *string
	storagePath string
	origName    *string
	mimeType    *string
	sizeBytes   *int64
}

func docsIn(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) map[string]exportedDoc {
	t.Helper()
	rows, err := pool.Query(orgScope(org), `
		SELECT id::text, title, tags, sensitivity, created_at, updated_at,
		       created_by::text, space_id::text, storage_path, original_filename,
		       mime_type, size_bytes
		FROM documents WHERE org_id = $1 AND deleted_at IS NULL`, org)
	if err != nil {
		t.Fatalf("list documents: %v", err)
	}
	defer rows.Close()
	out := map[string]exportedDoc{}
	for rows.Next() {
		var d exportedDoc
		if err := rows.Scan(&d.id, &d.title, &d.tags, &d.sensitivity, &d.createdAt, &d.updatedAt,
			&d.createdBy, &d.spaceID, &d.storagePath, &d.origName, &d.mimeType, &d.sizeBytes); err != nil {
			t.Fatalf("scan document: %v", err)
		}
		out[d.title] = d
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("list documents: %v", err)
	}
	return out
}

func versionsOf(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, docID string) map[int]string {
	t.Helper()
	rows, err := pool.Query(orgScope(org),
		`SELECT version, text FROM document_versions WHERE doc_id = $1::uuid ORDER BY version`, docID)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var n int
		var text string
		if err := rows.Scan(&n, &text); err != nil {
			t.Fatalf("scan version: %v", err)
		}
		out[n] = text
	}
	return out
}

func memoryKeysIn(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) map[string]string {
	t.Helper()
	repo := memInfra.NewPostgresMemoryRepository(pool)
	out := map[string]string{}
	for _, layer := range []memDomain.MemoryLayer{
		memDomain.LayerWorking, memDomain.LayerLongTerm, memDomain.LayerOrganizational,
	} {
		recs, err := repo.ListRecords(context.Background(), org, layer)
		if err != nil {
			t.Fatalf("list %s memory: %v", layer, err)
		}
		for _, r := range recs {
			out[string(r.Layer)+"/"+r.Key] = string(r.Value)
		}
	}
	return out
}

func decisionsIn(t *testing.T, pool *pgxpool.Pool, org uuid.UUID) []*memDomain.DecisionMemory {
	t.Helper()
	out, err := memInfra.NewPostgresMemoryRepository(pool).ListDecisions(context.Background(), org)
	if err != nil {
		t.Fatalf("list decisions: %v", err)
	}
	return out
}

// waitForImport polls a job to completion. The worker's tick is ten seconds, so
// the wait is generous for a reason.
func waitForImport(t *testing.T, svc *importer.Service, caller access.Caller, id string, within time.Duration) *importer.Job {
	t.Helper()
	deadline := time.Now().Add(within)
	var last string
	for time.Now().Before(deadline) {
		job, err := svc.GetJob(context.Background(), caller, id, false)
		if err != nil {
			t.Fatalf("get import: %v", err)
		}
		last = job.Status
		switch job.Status {
		case importer.ImportCompleted:
			return job
		case importer.ImportFailed:
			t.Fatalf("import failed: %s", job.Error)
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("import %s did not finish within %s (last status %q)", id, within, last)
	return nil
}

func TestImportRoundTrip(t *testing.T) {
	f := seedRoundTrip(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// --- export A -------------------------------------------------------
	exporter := newRoundTripExporter(t, f)
	authorA := f.caller(f.orgA, f.author, "admin")
	snap, err := exporter.Collect(ctx, authorA, portability.CollectOptions{Scope: portability.ScopeWorkspace})
	if err != nil {
		t.Fatalf("collect workspace A: %v", err)
	}
	if len(snap.Bundle.Items) != 2 {
		t.Fatalf("exported %d items, want the note and the file", len(snap.Bundle.Items))
	}
	var buf bytes.Buffer
	if err := portability.WriteArchive(ctx, &buf, snap); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	raw := buf.Bytes()
	verifyChecksums(t, unzip(t, raw))

	// --- import into B --------------------------------------------------
	svc := newRoundTripImporter(t, f)
	migratorB := f.caller(f.orgB, f.migrator, "admin")
	job, err := svc.Upload(ctx, migratorB, "roundtrip.zip", importer.FormatAuto, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("upload archive: %v", err)
	}
	go svc.RunImportWorkers(ctx, 1, discardLog())
	done := waitForImport(t, svc, migratorB, job.ID, 90*time.Second)

	if done.DetectedFormat != importer.FormatBreno {
		t.Errorf("archive was read as %q, want %q — the manifest is what identifies it",
			done.DetectedFormat, importer.FormatBreno)
	}
	if done.CreatedCount != 2 || done.UpdatedCount != 0 || done.SkippedCount != 0 || done.FailedCount != 0 {
		t.Fatalf("import report = created %d, updated %d, skipped %d, failed %d (warnings %v)",
			done.CreatedCount, done.UpdatedCount, done.SkippedCount, done.FailedCount, done.Warnings)
	}

	// --- equal items ----------------------------------------------------
	a := docsIn(t, f.pool, f.orgA)
	b := docsIn(t, f.pool, f.orgB)
	if len(b) != len(a) {
		t.Fatalf("workspace B holds %d items, A held %d", len(b), len(a))
	}
	for title, want := range a {
		got, ok := b[title]
		if !ok {
			t.Errorf("%q did not arrive in B", title)
			continue
		}
		if len(got.tags) != len(want.tags) {
			t.Errorf("%s: tags = %v, want %v", title, got.tags, want.tags)
		}
		for i := range want.tags {
			if i >= len(got.tags) || got.tags[i] != want.tags[i] {
				t.Errorf("%s: tags = %v, want %v", title, got.tags, want.tags)
				break
			}
		}
		if got.sensitivity != want.sensitivity {
			t.Errorf("%s: sensitivity = %q, want %q", title, got.sensitivity, want.sensitivity)
		}
		if !got.createdAt.Equal(want.createdAt) {
			t.Errorf("%s: created_at = %s, want %s", title, got.createdAt, want.createdAt)
		}
		if !got.updatedAt.Equal(want.updatedAt) {
			t.Errorf("%s: updated_at = %s, want %s", title, got.updatedAt, want.updatedAt)
		}
		if got.createdBy == nil || want.createdBy == nil || *got.createdBy != *want.createdBy {
			t.Errorf("%s: created_by = %v, want %v — the archive's author, not the importer",
				title, got.createdBy, want.createdBy)
		}
	}

	// --- the original file, byte for byte -------------------------------
	fileB, ok := b["Launch memo"]
	if !ok {
		t.Fatalf("the file-backed item did not arrive: %v", keysOf(b))
	}
	if fileB.origName == nil || *fileB.origName != "memo.txt" {
		t.Errorf("original_filename = %v, want memo.txt", fileB.origName)
	}
	if fileB.mimeType == nil || *fileB.mimeType != "text/plain" {
		t.Errorf("mime_type = %v, want text/plain", fileB.mimeType)
	}
	if fileB.sizeBytes == nil || *fileB.sizeBytes != int64(len(f.fileBlob)) {
		t.Errorf("size_bytes = %v, want %d", fileB.sizeBytes, len(f.fileBlob))
	}
	rc, err := f.store.Get(ctx, fileB.storagePath)
	if err != nil {
		t.Fatalf("open the imported file: %v", err)
	}
	gotBlob, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read the imported file: %v", err)
	}
	wantSum := sha256.Sum256(f.fileBlob)
	gotSum := sha256.Sum256(gotBlob)
	if hex.EncodeToString(gotSum[:]) != hex.EncodeToString(wantSum[:]) {
		t.Errorf("the imported file hashes to %s, the original to %s",
			hex.EncodeToString(gotSum[:]), hex.EncodeToString(wantSum[:]))
	}

	// --- versions -------------------------------------------------------
	noteB, ok := b["Quarterly review"]
	if !ok {
		t.Fatalf("the note did not arrive: %v", keysOf(b))
	}
	wantVersions := versionsOf(t, f.pool, f.orgA, a["Quarterly review"].id)
	gotVersions := versionsOf(t, f.pool, f.orgB, noteB.id)
	if len(gotVersions) != len(wantVersions) {
		t.Fatalf("versions = %v, want %v", gotVersions, wantVersions)
	}
	for n, text := range wantVersions {
		if gotVersions[n] != text {
			t.Errorf("version %d = %q, want %q", n, gotVersions[n], text)
		}
	}

	// --- spaces ---------------------------------------------------------
	if noteB.spaceID == nil || *noteB.spaceID != f.spaceB.String() {
		t.Errorf("space = %v, want B's Engineering space %s", noteB.spaceID, f.spaceB)
	}

	// --- collections ----------------------------------------------------
	colls, err := collections.NewService(f.client).List(orgScope(f.orgB), f.orgB.String(), f.migrator.String())
	if err != nil {
		t.Fatalf("list B's collections: %v", err)
	}
	if len(colls) != 1 || colls[0].Name != "Reviews" {
		t.Fatalf("collections = %+v, want one named Reviews", colls)
	}
	ids, err := collections.NewService(f.client).ListDocumentIDs(orgScope(f.orgB), f.orgB.String(), f.migrator.String(), colls[0].ID)
	if err != nil {
		t.Fatalf("list the collection's items: %v", err)
	}
	if len(ids) != 1 || ids[0] != noteB.id {
		t.Errorf("collection holds %v, want the imported note %s", ids, noteB.id)
	}

	// --- memory and decisions -------------------------------------------
	wantMemory := memoryKeysIn(t, f.pool, f.orgA)
	gotMemory := memoryKeysIn(t, f.pool, f.orgB)
	if len(gotMemory) != len(wantMemory) {
		t.Errorf("memory = %v, want %v", gotMemory, wantMemory)
	}
	for key, value := range wantMemory {
		if gotMemory[key] != value {
			t.Errorf("memory %s = %q, want %q", key, gotMemory[key], value)
		}
	}

	gotDecisions := decisionsIn(t, f.pool, f.orgB)
	if len(gotDecisions) != 1 {
		t.Fatalf("B holds %d decisions, want 1", len(gotDecisions))
	}
	if gotDecisions[0].DecisionName != "Move the release to the ninth" {
		t.Errorf("decision = %q", gotDecisions[0].DecisionName)
	}
	// The evidence ref must point at the item the import created, not at the id
	// it had in the workspace it came from — that id names nothing here.
	if len(gotDecisions[0].EvidenceRefs) != 1 || gotDecisions[0].EvidenceRefs[0] != noteB.id {
		t.Errorf("decision evidence = %v, want the imported note %s", gotDecisions[0].EvidenceRefs, noteB.id)
	}

	// --- import it again: nothing new -----------------------------------
	second, err := svc.Upload(ctx, migratorB, "roundtrip.zip", importer.FormatAuto, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("upload the archive a second time: %v", err)
	}
	again := waitForImport(t, svc, migratorB, second.ID, 90*time.Second)
	if again.CreatedCount != 0 {
		t.Errorf("the second import created %d items; a re-import must create none", again.CreatedCount)
	}
	if again.SkippedCount != 0 {
		t.Errorf("the second import skipped %d items; they are this archive's own, so they are updated, not skipped",
			again.SkippedCount)
	}
	if again.UpdatedCount != 2 {
		t.Errorf("the second import updated %d items, want 2", again.UpdatedCount)
	}
	if after := docsIn(t, f.pool, f.orgB); len(after) != len(b) {
		t.Errorf("B holds %d items after the second import, %d before", len(after), len(b))
	}
	if n := len(decisionsIn(t, f.pool, f.orgB)); n != 1 {
		t.Errorf("B holds %d decisions after the second import, want 1 — a re-import must not twin them", n)
	}
	if got := memoryKeysIn(t, f.pool, f.orgB); len(got) != len(wantMemory) {
		t.Errorf("memory after the second import = %v", got)
	}

	// --- the read rule still applies in B --------------------------------
	// The importer is an admin, so nothing here is withheld from them; what the
	// test can assert is that the imported items are ordinary workspace items
	// that the workspace's own read rule governs, rather than something the
	// import left in a state only the importer can see.
	plainB := f.caller(f.orgB, f.author, "member") // author is a member of B
	checker := access.NewChecker(f.pool)
	readable, err := checker.ReadableDocs(orgScope(f.orgB), plainB, []string{noteB.id, fileB.id})
	if err != nil {
		t.Fatalf("read the imported items as a member: %v", err)
	}
	if !readable[noteB.id] || !readable[fileB.id] {
		t.Errorf("internal items imported as workspace knowledge are unreadable to a member: %v", readable)
	}
}

func keysOf(m map[string]exportedDoc) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
