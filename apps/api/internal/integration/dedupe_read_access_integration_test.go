package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/quiz"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/metering"
	"github.com/google/uuid"
)

// Dedupe must never point a caller at an item they cannot read: the same
// bytes / URL as a restricted-space or confidential item is a NEW item for a
// caller outside that space / without that label (no existence leak, and
// their capture does not vanish into an item they cannot open), while a
// caller who can read it gets the existing item back as a duplicate.

func dedupeCleanup(t *testing.T, f *readAccessFixture) {
	t.Cleanup(func() {
		ctx := orgScope(f.org)
		_, _ = f.pool.Exec(ctx, `DELETE FROM processing_jobs WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, f.org)
		_, _ = f.pool.Exec(ctx, `DELETE FROM evidence WHERE doc_id IN (SELECT id FROM documents WHERE org_id = $1)`, f.org)
		_, _ = f.pool.Exec(ctx, `DELETE FROM documents WHERE org_id = $1`, f.org)
	})
}

func TestDedupeReadAccess_Upload(t *testing.T) {
	f := seedReadAccess(t)
	dedupeCleanup(t, f)
	svc := newIngestionForTest(t, f.pool)
	svc.SetReadAccess(access.NewChecker(f.pool))

	ingest := func(ctx context.Context, body []byte) (string, bool) {
		t.Helper()
		src := sources.NewUploadSource(f.org.String(), "note.md", "text/markdown", int64(len(body)), bytes.NewReader(body))
		resp, err := svc.Ingest(postgres.WithOrgID(ctx, f.org), src)
		if err != nil {
			t.Fatalf("ingest: %v", err)
		}
		return resp.ID, resp.Duplicate
	}

	for _, target := range []struct {
		name string
		doc  uuid.UUID
	}{{"restricted space", f.docS}, {"confidential label", f.docConf}} {
		body := []byte("# Board pack\n\n" + target.name + " " + uuid.NewString() + "\n")
		mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET content_hash = $1 WHERE id = $2`, fmt.Sprintf("%x", sha256.Sum256(body)), target.doc)

		// HTTP upload (single + bulk share Ingest) as the request identity.
		id, dup := ingest(f.httpCtx(f.granted), body)
		if !dup || id != target.doc.String() {
			t.Errorf("%s: granted upload got (%s, duplicate=%v), want duplicate of %s", target.name, id, dup, target.doc)
		}
		id, dup = ingest(f.httpCtx(f.plain), body)
		if dup || id == target.doc.String() {
			t.Errorf("%s: plain upload got (%s, duplicate=%v), want a new item", target.name, id, dup)
		}
		plainCopy := id
		// Re-upload by plain resolves to plain's own copy, not a third one.
		id, dup = ingest(f.httpCtx(f.plain), body)
		if !dup || id != plainCopy {
			t.Errorf("%s: plain re-upload got (%s, duplicate=%v), want duplicate of its own %s", target.name, id, dup, plainCopy)
		}
		// Extension / WhatsApp path: explicit creator, no request identity.
		// Plain still never reaches the restricted item…
		id, dup = ingest(docattr.WithCreator(context.Background(), f.plain.String()), body)
		if id == target.doc.String() {
			t.Errorf("%s: plain (creator-only) upload was handed %s", target.name, target.doc)
		}
		// …while admin's membership role (role grant + space member) is
		// resolved and dedupes onto a readable copy.
		id, dup = ingest(docattr.WithCreator(context.Background(), f.admin.String()), body)
		if !dup || (id != target.doc.String() && id != plainCopy) {
			t.Errorf("%s: admin (creator-only) upload got (%s, duplicate=%v), want a duplicate", target.name, id, dup)
		}
	}

	// A failed restricted item is not "retried" by someone who cannot read it.
	body := []byte("# Failed board pack " + uuid.NewString() + "\n")
	mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET content_hash = $1, status = 'failed' WHERE id = $2`, fmt.Sprintf("%x", sha256.Sum256(body)), f.docS)
	if id, dup := ingest(docattr.WithCreator(context.Background(), f.plain.String()), body); dup || id == f.docS.String() {
		t.Errorf("plain (creator-only) upload of failed restricted bytes got (%s, duplicate=%v), want a new item", id, dup)
	}
}

func TestDedupeReadAccess_LinkCapture(t *testing.T) {
	f := seedReadAccess(t)
	dedupeCleanup(t, f)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := services.NewCaptureService(postgres.NewDocumentRepository(f.client), postgres.NewEvidenceRepository(f.client),
		postgres.NewProcessingJobRepository(f.client), metering.NewService(nil), nil, log)
	svc.SetReadAccess(access.NewChecker(f.pool))

	for _, target := range []struct {
		name string
		doc  uuid.UUID
	}{{"restricted space", f.docS}, {"confidential label", f.docConf}} {
		// An IP literal keeps the SSRF check off DNS.
		link := "https://93.184.216.34/" + uuid.NewString()
		mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET source_url = $1 WHERE id = $2`, link, target.doc)

		res, err := svc.QueueCaptureBulk(f.httpCtx(f.plain), f.org.String(), []string{link}, "")
		if err != nil || len(res) != 1 || res[0].DocumentID == "" {
			t.Fatalf("%s: plain bulk capture: %v %+v", target.name, err, res)
		}
		if res[0].DocumentID == target.doc.String() {
			t.Errorf("%s: plain bulk capture was handed the unreadable item %s", target.name, target.doc)
		}
		plainCopy := res[0].DocumentID

		doc, _, dup, err := svc.QueueCaptureReportingDuplicate(f.httpCtx(f.plain), f.org.String(), link, "", nil)
		if err != nil {
			t.Fatalf("%s: plain capture: %v", target.name, err)
		}
		if !dup || doc.ID != plainCopy {
			t.Errorf("%s: plain re-capture got (%s, duplicate=%v), want its own %s", target.name, doc.ID, dup, plainCopy)
		}

		doc, _, dup, err = svc.QueueCaptureReportingDuplicate(f.httpCtx(f.granted), f.org.String(), link, "", nil)
		if err != nil {
			t.Fatalf("%s: granted capture: %v", target.name, err)
		}
		if !dup || doc.ID != target.doc.String() {
			t.Errorf("%s: granted capture got (%s, duplicate=%v), want duplicate of %s", target.name, doc.ID, dup, target.doc)
		}

		// Extension path: creator pinned, no request identity. The token
		// middleware scopes the extension's request to its org (the connection
		// hook reads the org off the context), so the fixture carries it too.
		link2 := "https://93.184.216.34/" + uuid.NewString()
		mustExec(t, orgScope(f.org), f.pool, `UPDATE documents SET source_url = $1 WHERE id = $2`, link2, target.doc)
		res, err = svc.QueueCaptureBulk(postgres.WithOrgID(docattr.WithCreator(context.Background(), f.plain.String()), f.org), f.org.String(), []string{link2}, "")
		if err != nil || len(res) != 1 || res[0].DocumentID == "" {
			t.Fatalf("%s: extension capture: %v %+v", target.name, err, res)
		}
		if res[0].DocumentID == target.doc.String() {
			t.Errorf("%s: extension capture by plain was handed the unreadable item %s", target.name, target.doc)
		}
	}
}

func TestQuizReadAccess(t *testing.T) {
	f := seedReadAccess(t)
	qs := map[uuid.UUID]uuid.UUID{} // doc → question
	for _, d := range []uuid.UUID{f.docNormal, f.docConf, f.docS, f.docPriv} {
		quizID, qID := uuid.New(), uuid.New()
		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO quizzes (id, org_id, doc_id) VALUES ($1,$2,$3)`, quizID, f.org, d)
		mustExec(t, orgScope(f.org), f.pool, `INSERT INTO quiz_questions (id, quiz_id, org_id, question, options, due_at)
			VALUES ($1,$2,$3,'Q?','["a","b"]', CURRENT_TIMESTAMP - interval '1 hour')`, qID, quizID, f.org)
		qs[d] = qID
	}
	svc := quiz.NewService(f.client, nil)
	ctx := orgScope(f.org)

	for _, u := range []uuid.UUID{f.plain, f.granted, f.admin} {
		due, err := svc.ListDue(ctx, f.org, f.caller(u), 50)
		if err != nil {
			t.Fatalf("list due: %v", err)
		}
		got := map[string]bool{}
		for _, q := range due {
			got[q.DocID] = true
		}
		f.expectDocs(t, "quiz due", u, got)
		if got[f.docPriv.String()] != (u == f.granted) {
			t.Errorf("quiz due: private item present=%v for %s", got[f.docPriv.String()], f.name(u))
		}
	}

	if _, err := svc.RecordReview(ctx, f.org, f.caller(f.plain), qs[f.docS], true); !errors.Is(err, quiz.ErrQuestionNotFound) {
		t.Errorf("plain review of a restricted question: err=%v, want not found", err)
	}
	if _, err := svc.RecordReview(ctx, f.org, f.caller(f.granted), qs[f.docS], true); err != nil {
		t.Errorf("granted review: %v", err)
	}
}
