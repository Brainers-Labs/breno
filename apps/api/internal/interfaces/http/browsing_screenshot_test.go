package http

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/featureflags"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

func screenshotRequest(t *testing.T, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "shot.png")
	_, _ = fw.Write(payload)
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/browsing/capture", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	ctx := context.WithValue(req.Context(), browsingIdentityKey{}, BrowsingIdentity{OrgID: uuid.NewString(), UserID: uuid.NewString()})
	return req.WithContext(ctx)
}

func TestBrowsingScreenshot_RefusedWithoutVision(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)
	h.SetIngestionService(&services.DocumentIngestionService{})
	w := httptest.NewRecorder()
	h.Capture(w, screenshotRequest(t, []byte("\x89PNG\r\n\x1a\nxxxx")))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 when no vision provider is configured", w.Code)
	}
}

func TestBrowsingScreenshot_RejectsNonImage(t *testing.T) {
	h := NewBrowsingHandler(featureflags.NewService(nil), nil, nil, nil)
	h.SetIngestionService(&services.DocumentIngestionService{})
	h.SetVisionConfigured(true)
	w := httptest.NewRecorder()
	h.Capture(w, screenshotRequest(t, []byte("%PDF-1.4 not an image")))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a non-image upload", w.Code)
	}
}

// The token middleware scopes database access to the token's org, as the
// session middleware does — without it, RLS hides every row from captures.
func TestRequireExtensionToken_ScopesDatabaseToTokenOrg(t *testing.T) {
	org := uuid.New()
	mw := RequireExtensionToken(fakeBrowsingVerifier{identity: BrowsingIdentity{OrgID: org.String(), UserID: uuid.NewString()}})
	var got uuid.UUID
	var ok bool
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = postgres.OrgIDFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodPost, "/browsing/capture", nil)
	req.Header.Set("Authorization", "Bearer sirmx_mcp_good")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !ok || got != org {
		t.Fatalf("org scope = %v (ok=%v), want %v", got, ok, org)
	}
}
