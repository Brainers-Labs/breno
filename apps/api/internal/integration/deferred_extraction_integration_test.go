package integration

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage/local"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// slowPDF stands in for a scanned PDF: read inside an upload request it asks to
// be deferred, and read by the worker it produces the page text.
type slowPDF struct{ full atomic.Int32 }

func (s *slowPDF) Supports(m string) bool { return m == "application/pdf" }
func (s *slowPDF) Extract(ctx context.Context, _ io.Reader) (extractor.ExtractedDocument, error) {
	if extractor.IsDeferring(ctx) {
		return extractor.ExtractedDocument{PageCount: 3}, extractor.ErrDeferred
	}
	s.full.Add(1)
	return extractor.ExtractedDocument{RawText: "--- Page 1 ---\nBoard minutes", PageCount: 3, WordCount: 3, CharacterCount: 28}, nil
}

type countingBilling struct {
	debits []int64
	keys   []string
}

func (c *countingBilling) Debit(_ context.Context, _ uuid.UUID, coins int64, key, _ string) error {
	c.debits = append(c.debits, coins)
	c.keys = append(c.keys, key)
	return nil
}

// A scan is stored and queued at once; the worker reads it later, once, and the
// wallet is charged for the pages actually read - not at upload.
func TestDeferredExtraction_UploadReturnsAtOnceAndTheWorkerReadsTheFile(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	org := orgs[0]
	client := &postgres.Client{Pool: pool}
	reg := extractor.NewRegistry()
	slow := &slowPDF{}
	reg.Register(slow)
	bill := &countingBilling{}
	svc := services.NewDocumentIngestionService(
		postgres.NewDocumentRepository(client),
		postgres.NewEvidenceRepository(client),
		services.NewProcessingJobService(postgres.NewProcessingJobRepository(client)),
		reg, local.NewLocalStorage(t.TempDir()), security.NewNoOpScanner(),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	svc.SetBilling(bill)

	body := append([]byte("%PDF-1.4\n"), []byte(uuid.NewString())...)
	ctx := postgres.WithOrgID(context.Background(), org)
	resp, err := svc.Ingest(ctx, sources.NewUploadSource(org.String(), "scan.pdf", "application/pdf", int64(len(body)), bytes.NewReader(body)))
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if resp.Status != "queued" || resp.JobID == "" {
		t.Fatalf("response = %+v, want a queued document with a job", resp)
	}
	if slow.full.Load() != 0 {
		t.Fatal("the slow read ran inside the upload")
	}
	if len(bill.debits) != 0 {
		t.Fatalf("charged %v at upload, before any page was read", bill.debits)
	}
	var evidence int
	_ = pool.QueryRow(orgScope(org), `SELECT COUNT(*) FROM evidence WHERE doc_id = $1`, resp.ID).Scan(&evidence)
	if evidence != 0 {
		t.Fatalf("%d evidence rows before the worker ran", evidence)
	}

	doc := &entities.Document{ID: resp.ID, OrgID: org.String(), StoragePath: storagePathOf(t, pool, org, resp.ID), MimeType: strPtr("application/pdf")}
	if err := svc.ExtractStored(ctx, doc); err != nil {
		t.Fatalf("ExtractStored: %v", err)
	}
	_ = pool.QueryRow(orgScope(org), `SELECT COUNT(*) FROM evidence WHERE doc_id = $1`, resp.ID).Scan(&evidence)
	if evidence != 1 || slow.full.Load() != 1 {
		t.Fatalf("evidence=%d reads=%d, want 1 and 1", evidence, slow.full.Load())
	}
	if len(bill.debits) != 1 || bill.debits[0] != 3 || !strings.HasPrefix(bill.keys[0], "ingest_") {
		t.Fatalf("debits=%v keys=%v, want one charge of 3 coins (one per page)", bill.debits, bill.keys)
	}

	// A retried job must not read, save or charge twice.
	if err := svc.ExtractStored(ctx, doc); err != nil {
		t.Fatalf("second ExtractStored: %v", err)
	}
	_ = pool.QueryRow(orgScope(org), `SELECT COUNT(*) FROM evidence WHERE doc_id = $1`, resp.ID).Scan(&evidence)
	if evidence != 1 || slow.full.Load() != 1 || len(bill.debits) != 1 {
		t.Fatalf("repeat changed things: evidence=%d reads=%d debits=%v", evidence, slow.full.Load(), bill.debits)
	}
}

func TestDeferredExtraction_AFileThatCannotBeReadIsAnErrorNotEmptyText(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	svc := newIngestionForTest(t, pool)
	err := svc.ExtractStored(postgres.WithOrgID(context.Background(), orgs[0]),
		&entities.Document{ID: uuid.NewString(), OrgID: orgs[0].String(), StoragePath: "", MimeType: strPtr("application/pdf")})
	if err == nil {
		t.Fatal("want an error for a document with no stored file")
	}
}

func strPtr(s string) *string { return &s }

func storagePathOf(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, id string) string {
	t.Helper()
	var p string
	if err := pool.QueryRow(orgScope(org), `SELECT storage_path FROM documents WHERE id = $1`, id).Scan(&p); err != nil {
		t.Fatalf("load storage path: %v", err)
	}
	return p
}
