package integration

import (
	"context"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// fakeIngestor records IngestText calls so the test can assert import/share
// routing without running the real LLM pipeline.
type fakeIngestor struct {
	calls []struct{ org, provider, title, content string }
}

func (f *fakeIngestor) IngestText(_ context.Context, org, provider, title, content string) error {
	f.calls = append(f.calls, struct{ org, provider, title, content string }{org, provider, title, content})
	return nil
}

// TestPortability_ExportImportShare exercises PE Phase C against a live DB: a
// seeded document exports with its content + citations, imports into another
// org, and shares only when the caller belongs to the destination.
func TestPortability_ExportImportShare(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}

	orgA := uuid.New()
	orgB := uuid.New()
	orgC := uuid.New()
	docID := uuid.New()
	userID := uuid.New()
	ctx := orgScope(orgA)

	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgA), `DELETE FROM evidence WHERE doc_id = $1`, docID)
		_, _ = pool.Exec(orgScope(orgA), `DELETE FROM documents WHERE id = $1`, docID)
		_, _ = pool.Exec(ctx, `DELETE FROM organization_members WHERE user_id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = ANY($1)`, []uuid.UUID{orgA, orgB, orgC})
	})

	// Seed: orgs A/B/C; a completed document in A with two evidence spans; and a
	// user who belongs to B (the allowed share target) but not C.
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Org A'),($2,'Org B'),($3,'Org C')`, orgA, orgB, orgC)
	mustExec(t, context.Background(), pool, `INSERT INTO users (id, email, name, status) VALUES ($1,$2,'U','active')`, userID, "port-"+uuid.NewString()[:8]+"@example.com")
	mustExec(t, context.Background(), pool, `INSERT INTO organization_members (org_id, user_id, role) VALUES ($1,$2,'admin')`, orgB, userID)
	mustExec(t, orgScope(orgA), pool, `INSERT INTO documents (id, org_id, title, content_hash, storage_path, status) VALUES ($1,$2,'Quarterly Notes','hash-port','','completed')`, docID, orgA)
	mustExec(t, orgScope(orgA), pool, `INSERT INTO evidence (doc_id, extracted_text, confidence_score) VALUES ($1,'The roadmap ships in Q3.',0.9),($1,'Budget is approved.',0.8)`, docID)

	docRepo := postgres.NewDocumentRepository(client)
	evRepo := postgres.NewEvidenceRepository(client)
	entRepo := postgres.NewAIEntityRepository(client)
	relRepo := postgres.NewAIRelationshipRepository(client)
	anRepo := postgres.NewAIAnalysisResultRepository(client)
	ing := &fakeIngestor{}
	svc := portability.NewService(client, docRepo, evRepo, entRepo, relRepo, anRepo, ing)

	// Export org A.
	bundle, err := svc.Export(ctx, access.Caller{OrgID: orgA.String(), UserID: userID.String()}, nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(bundle.Documents) != 1 {
		t.Fatalf("expected 1 exported doc, got %d", len(bundle.Documents))
	}
	bd := bundle.Documents[0]
	if bd.Title != "Quarterly Notes" || len(bd.Citations) != 2 {
		t.Fatalf("unexpected exported doc: %+v", bd)
	}
	if bd.Content == "" || !strings.Contains(bd.Content, "roadmap ships") {
		t.Fatalf("content not reconstructed from evidence: %q", bd.Content)
	}

	// Import the bundle into org B.
	if _, err := svc.Import(ctx, orgB.String(), bundle); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(ing.calls) != 1 || ing.calls[0].org != orgB.String() || ing.calls[0].provider != "import" {
		t.Fatalf("import did not route to org B: %+v", ing.calls)
	}

	// Share A's doc into org B (member) — allowed.
	ing.calls = nil
	if _, err := svc.ShareToOrg(ctx, access.Caller{OrgID: orgA.String(), UserID: userID.String()}, orgB.String(), []string{docID.String()}); err != nil {
		t.Fatalf("share to member org: %v", err)
	}
	if len(ing.calls) != 1 || ing.calls[0].org != orgB.String() || ing.calls[0].provider != "shared" {
		t.Fatalf("share did not route to org B as 'shared': %+v", ing.calls)
	}

	// Share into org C (not a member) — refused, and nothing ingested.
	ing.calls = nil
	if _, err := svc.ShareToOrg(ctx, access.Caller{OrgID: orgA.String(), UserID: userID.String()}, orgC.String(), []string{docID.String()}); err != portability.ErrNotAMemberOfTarget {
		t.Fatalf("expected ErrNotAMemberOfTarget sharing to non-member org, got %v", err)
	}
	if len(ing.calls) != 0 {
		t.Fatalf("nothing should be ingested on a refused share, got %+v", ing.calls)
	}
}
