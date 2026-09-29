package http

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/shared/types"

	"github.com/google/uuid"
)

func photoUpload(t *testing.T, contentType string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	pw, err := mw.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="file"; filename="photo.jpg"`},
		"Content-Type":        {contentType},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = pw.Write([]byte{0xFF, 0xD8, 0xFF, 0x00, 0x00})
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/photo/describe", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{UserID: uuid.New(), OrganizationID: uuid.New()},
	}))
}

func TestPhotoDescribe_RequiresAuth(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/photo/describe", nil)
	NewPhotoHandler(nil).Describe(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestPhotoDescribe_Unconfigured(t *testing.T) {
	w := httptest.NewRecorder()
	NewPhotoHandler(nil).Describe(w, photoUpload(t, "image/jpeg"))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 with no vision extractor at all", w.Code)
	}
}

// A vision extractor that exists but has no provider configured must also
// answer unavailable, never a 200 with the extractor's labeled placeholder
// presented as if it were the photo's content.
func TestPhotoDescribe_NoProviderConfigured(t *testing.T) {
	w := httptest.NewRecorder()
	NewPhotoHandler(extractor.NewImageVisionExtractor()).Describe(w, photoUpload(t, "image/jpeg"))
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "not configured or call failed") {
		t.Fatalf("status = %d body = %s — must not leak the extractor's placeholder text", w.Code, w.Body.String())
	}
}

func TestPhotoDescribe_ReturnsText(t *testing.T) {
	vision := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(context.Context, string, []byte) (string, error) {
			return "Order #1042, Ada Obi, $120.00, Paid, 12 days ago", nil
		},
	})
	w := httptest.NewRecorder()
	NewPhotoHandler(vision).Describe(w, photoUpload(t, "image/jpeg"))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Order #1042") {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.String())
	}
}

func TestPhotoDescribe_ProviderFailureIsReported(t *testing.T) {
	vision := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(context.Context, string, []byte) (string, error) { return "", context.DeadlineExceeded },
	})
	w := httptest.NewRecorder()
	NewPhotoHandler(vision).Describe(w, photoUpload(t, "image/jpeg"))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 — a failed call must not be silently swallowed", w.Code)
	}
}

func TestPhotoDescribe_EmptyUploadIsBadRequest(t *testing.T) {
	vision := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(context.Context, string, []byte) (string, error) { return "should not be reached", nil },
	})
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	pw, _ := mw.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="file"; filename="photo.jpg"`},
		"Content-Type":        {"image/jpeg"},
	})
	_, _ = pw.Write(nil) // zero-byte file
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/photo/describe", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{
		Identity: &types.Identity{UserID: uuid.New(), OrganizationID: uuid.New()},
	}))
	w := httptest.NewRecorder()
	NewPhotoHandler(vision).Describe(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an empty upload — that's the client's problem, not the server's", w.Code)
	}
}

func TestPhotoDescribe_RejectsUnsupportedType(t *testing.T) {
	vision := extractor.NewImageVisionExtractor(extractor.ImageVisionConfig{
		MockResponseFn: func(context.Context, string, []byte) (string, error) { return "should not be reached", nil },
	})
	w := httptest.NewRecorder()
	NewPhotoHandler(vision).Describe(w, photoUpload(t, "application/pdf"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a non-image upload", w.Code)
	}
}
