package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/services"
)

func newTestCaptureHandler() *CaptureHandler {
	return NewCaptureHandler(services.NewCaptureService(nil, nil, nil, nil, nil, nil))
}

func TestCaptureHandler_Capture_InvalidJSONBody(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Capture(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestCaptureHandler_Capture_MissingURL(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture", bytes.NewBufferString(`{"depth":"concise"}`))
	rec := httptest.NewRecorder()

	h.Capture(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a missing url, got %d", rec.Code)
	}
}

func TestCaptureHandler_Capture_RequiresIdentity(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture", bytes.NewBufferString(`{"url":"https://example.com"}`))
	rec := httptest.NewRecorder()

	h.Capture(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity (past validation), got %d", rec.Code)
	}
}

func TestCaptureHandler_CaptureBulk_InvalidJSONBody(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture/bulk", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.CaptureBulk(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestCaptureHandler_CaptureBulk_EmptyURLs(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture/bulk", bytes.NewBufferString(`{"urls":[]}`))
	rec := httptest.NewRecorder()

	h.CaptureBulk(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for an empty urls array, got %d", rec.Code)
	}
}

func TestCaptureHandler_CaptureBulk_RequiresIdentity(t *testing.T) {
	h := newTestCaptureHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/capture/bulk", bytes.NewBufferString(`{"urls":["https://example.com"]}`))
	rec := httptest.NewRecorder()

	h.CaptureBulk(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity (past validation), got %d", rec.Code)
	}
}
