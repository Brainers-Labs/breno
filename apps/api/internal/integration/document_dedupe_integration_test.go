package integration

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage/local"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Content-hash dedupe is per workspace: identical bytes in two workspaces are
// two documents (and neither learns the other's id); a repeat upload in the
// same workspace returns the existing document flagged as a duplicate; a
// repeat of a document whose processing failed re-queues it.

func newIngestionForTest(t *testing.T, pool *pgxpool.Pool) *services.DocumentIngestionService {
	t.Helper()
	client := &postgres.Client{Pool: pool}
	reg := extractor.NewRegistry()
	reg.Register(extractor.NewTextExtractor())
	return services.NewDocumentIngestionService(
		postgres.NewDocumentRepository(client),
		postgres.NewEvidenceRepository(client),
		services.NewProcessingJobService(postgres.NewProcessingJobRepository(client)),
		reg,
		local.NewLocalStorage(t.TempDir()),
		security.NewNoOpScanner(),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func ingestBytes(t *testing.T, svc *services.DocumentIngestionService, orgID uuid.UUID, body []byte) *dto.UploadResponse {
	t.Helper()
	src := sources.NewUploadSource(orgID.String(), "note.md", "text/markdown", int64(len(body)), bytes.NewReader(body))
	resp, err := svc.Ingest(postgres.WithOrgID(context.Background(), orgID), src)
	if err != nil {
		t.Fatalf("ingest into %s: %v", orgID, err)
	}
	return resp
}

func dedupeOrgs(t *testing.T, pool *pgxpool.Pool, n int) []uuid.UUID {
	t.Helper()
	orgs := make([]uuid.UUID, n)
	for i := range orgs {
		orgs[i] = uuid.New()
		// organizations is the tenant root, not itself under RLS.
		mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'Dedupe Org')`, orgs[i])
	}
	t.Cleanup(func() {
		// documents/evidence are tenant-scoped, so each org's rows are removed
		// under that org's scope. processing_jobs is a global queue.
		for _, org := range orgs {
			c := orgScope(org)
			_, _ = pool.Exec(c, `DELETE FROM processing_jobs WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, org)
			_, _ = pool.Exec(c, `DELETE FROM evidence WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, org)
			_, _ = pool.Exec(c, `DELETE FROM documents WHERE org_id = $1`, org)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = ANY($1)`, orgs)
	})
	return orgs
}

func uniqueNote() []byte {
	return []byte("# Dedupe note\n\nThe quarterly launch checklist lives here. " + uuid.NewString() + "\n")
}

func TestDedupe_SameBytesInTwoOrgsAreTwoDocuments(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 2)
	svc := newIngestionForTest(t, pool)
	body := uniqueNote()

	a := ingestBytes(t, svc, orgs[0], body)
	b := ingestBytes(t, svc, orgs[1], body)
	if a.Duplicate || b.Duplicate {
		t.Fatalf("first upload in each org must not be a duplicate: a=%v b=%v", a.Duplicate, b.Duplicate)
	}
	if a.ID == b.ID {
		t.Fatalf("org B was handed org A's document id %s", a.ID)
	}
	var owner uuid.UUID
	if err := pool.QueryRow(orgScope(orgs[1]), `SELECT org_id FROM documents WHERE id = $1`, b.ID).Scan(&owner); err != nil {
		t.Fatalf("load org B's doc: %v", err)
	}
	if owner != orgs[1] {
		t.Fatalf("org B's upload belongs to %s, want %s", owner, orgs[1])
	}
}

func TestDedupe_SameOrgReturnsExistingWithFlag(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	svc := newIngestionForTest(t, pool)
	body := uniqueNote()

	first := ingestBytes(t, svc, orgs[0], body)
	again := ingestBytes(t, svc, orgs[0], body)
	if !again.Duplicate || again.ID != first.ID {
		t.Fatalf("repeat upload: want duplicate of %s, got duplicate=%v id=%s", first.ID, again.Duplicate, again.ID)
	}
	if again.Reprocessed {
		t.Fatal("a healthy duplicate must not be reprocessed")
	}
	var n int
	_ = pool.QueryRow(orgScope(orgs[0]), `SELECT COUNT(*) FROM documents WHERE org_id = $1`, orgs[0]).Scan(&n)
	if n != 1 {
		t.Fatalf("want 1 document in the org, got %d", n)
	}

	// A soft-deleted document is not a duplicate: re-uploading adds it anew.
	mustExec(t, orgScope(orgs[0]), pool, `UPDATE documents SET deleted_at = NOW() WHERE id = $1`, first.ID)
	fresh := ingestBytes(t, svc, orgs[0], body)
	if fresh.Duplicate || fresh.ID == first.ID {
		t.Fatalf("upload after delete must create a new document, got duplicate=%v id=%s", fresh.Duplicate, fresh.ID)
	}
}

func TestDedupe_FailedDocumentIsReprocessed(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	svc := newIngestionForTest(t, pool)
	body := uniqueNote()
	ctx := orgScope(orgs[0])

	first := ingestBytes(t, svc, orgs[0], body)
	mustExec(t, ctx, pool, `UPDATE documents SET status = 'failed' WHERE id = $1`, first.ID)
	mustExec(t, ctx, pool, `UPDATE processing_jobs SET status = 'failed' WHERE doc_id = $1`, first.ID)

	retry := ingestBytes(t, svc, orgs[0], body)
	if retry.ID != first.ID || retry.Duplicate || !retry.Reprocessed {
		t.Fatalf("want failed doc %s reprocessed, got id=%s duplicate=%v reprocessed=%v", first.ID, retry.ID, retry.Duplicate, retry.Reprocessed)
	}
	if retry.JobID == "" || retry.JobID == first.JobID {
		t.Fatalf("want a fresh processing job, got %q (first %q)", retry.JobID, first.JobID)
	}
	var status, jobStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM documents WHERE id = $1`, first.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM processing_jobs WHERE id = $1`, retry.JobID).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if status != "queued" || jobStatus != "queued" {
		t.Fatalf("want doc and job queued, got doc=%s job=%s", status, jobStatus)
	}
	var docs, evidence int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM documents WHERE org_id = $1`, orgs[0]).Scan(&docs)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM evidence WHERE doc_id = $1`, first.ID).Scan(&evidence)
	if docs != 1 || evidence != 1 {
		t.Fatalf("reprocess must reuse the doc and its text: docs=%d evidence=%d", docs, evidence)
	}

	// Evidence missing (failed before text was kept): restored from the upload.
	mustExec(t, ctx, pool, `UPDATE documents SET status = 'failed' WHERE id = $1`, first.ID)
	mustExec(t, ctx, pool, `DELETE FROM evidence WHERE doc_id = $1`, first.ID)
	again := ingestBytes(t, svc, orgs[0], body)
	if !again.Reprocessed || again.ID != first.ID {
		t.Fatalf("want reprocess again, got %+v", again)
	}
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM evidence WHERE doc_id = $1`, first.ID).Scan(&evidence)
	if evidence != 1 {
		t.Fatalf("want extracted text restored, got %d evidence rows", evidence)
	}
}
