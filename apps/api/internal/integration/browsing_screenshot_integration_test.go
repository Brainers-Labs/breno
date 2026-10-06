package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/featureflags"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage/local"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

type fixedTokenVerifier struct{ ident dochttp.BrowsingIdentity }

func (v fixedTokenVerifier) VerifyToken(context.Context, string) (dochttp.BrowsingIdentity, error) {
	return v.ident, nil
}

// The extension's screenshot goes to /browsing/capture with its MCP token
// (it used to post to the session-only /documents/upload and always got a
// 401). It is ingested into the token's org, through the same pipeline as an
// uploaded image, with no augmented_browsing flag needed.
func TestBrowsingScreenshotCapture_IngestsIntoTokenOrg(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	org, user := orgs[0], uuid.New()

	client := &postgres.Client{Pool: pool}
	reg := extractor.NewRegistry()
	reg.Register(extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(ctx context.Context, mime string, data []byte) (string, error) {
			// The tenant scope set by the token middleware reaches the pipeline.
			if got, ok := postgres.OrgIDFromContext(ctx); !ok || got != org {
				t.Errorf("ingestion ran with org scope %v (ok=%v), want %v", got, ok, org)
			}
			return "Dashboard shows 42 open incidents", nil
		},
	}))
	ingestion := services.NewDocumentIngestionService(
		postgres.NewDocumentRepository(client),
		postgres.NewEvidenceRepository(client),
		services.NewProcessingJobService(postgres.NewProcessingJobRepository(client)),
		reg, local.NewLocalStorage(t.TempDir()), security.NewNoOpScanner(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	h := dochttp.NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil) // flag service: everything off
	h.SetIngestionService(ingestion)
	h.SetVisionConfigured(true)
	srv := dochttp.RequireExtensionToken(fixedTokenVerifier{dochttp.BrowsingIdentity{OrgID: org.String(), UserID: user.String()}})(http.HandlerFunc(h.Capture))

	var img bytes.Buffer
	_ = png.Encode(&img, image.NewGray(image.Rect(0, 0, 8, 8)))
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "screenshot.png")
	_, _ = fw.Write(img.Bytes())
	_ = mw.WriteField("url", "https://status.example.com")
	_ = mw.WriteField("title", "Status")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/browsing/capture", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer sirmx_mcp_test")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data struct {
			DocumentID string `json:"document_id"`
			JobID      string `json:"job_id"`
			Type       string `json:"type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.Type != "screenshot" || resp.Data.JobID == "" {
		t.Fatalf("response = %+v", resp.Data)
	}

	var owner uuid.UUID
	var text string
	err := pool.QueryRow(context.Background(), `
		SELECT d.org_id, e.extracted_text FROM documents d JOIN evidence e ON e.doc_id = d.id WHERE d.id = $1`,
		resp.Data.DocumentID).Scan(&owner, &text)
	if err != nil {
		t.Fatalf("load captured document: %v", err)
	}
	if owner != org {
		t.Errorf("document belongs to %s, want the token's org %s", owner, org)
	}
	if text != "Dashboard shows 42 open incidents" {
		t.Errorf("extracted text = %q", text)
	}
}
