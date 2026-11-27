package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/domain/entities"

	"github.com/google/uuid"
)

type fakeCapture struct {
	doc      *entities.Document
	job      *entities.ProcessingJob
	dup      bool
	capture  error
	bulk     []services.BulkCaptureResult
	bulkErr  error
}

func (f *fakeCapture) QueueCaptureReportingDuplicate(context.Context, string, string, string, []string) (*entities.Document, *entities.ProcessingJob, bool, error) {
	return f.doc, f.job, f.dup, f.capture
}
func (f *fakeCapture) QueueCaptureBulk(context.Context, string, []string, string) ([]services.BulkCaptureResult, error) {
	return f.bulk, f.bulkErr
}

func captureRequest(t *testing.T, h *CaptureHandler, fn func(http.ResponseWriter, *http.Request), body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), uuid.New())
	fn(rec, req)
	return rec
}

func TestCaptureHandler_Capture(t *testing.T) {
	doc := &entities.Document{ID: uuid.NewString(), Status: "queued"}
	job := &entities.ProcessingJob{ID: uuid.NewString()}
	h := NewCaptureHandler(&fakeCapture{doc: doc, job: job})
	if rec := captureRequest(t, h, h.Capture, `{"url":"https://example.com","visibility":"workspace"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("success = %d: %s", rec.Code, rec.Body)
	}
	if rec := captureRequest(t, h, h.Capture, `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", rec.Code)
	}
	if rec := captureRequest(t, h, h.Capture, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing url = %d", rec.Code)
	}

	for _, tc := range []struct {
		err  error
		want int
	}{
		{services.ErrUploadLimitReached, http.StatusTooManyRequests},
		{services.ErrBlockedURL, http.StatusUnprocessableEntity},
		{services.ErrShareNotPublic, http.StatusUnprocessableEntity},
		{errors.New("boom"), http.StatusInternalServerError},
	} {
		hh := NewCaptureHandler(&fakeCapture{capture: tc.err})
		if rec := captureRequest(t, hh, hh.Capture, `{"url":"https://example.com","visibility":"workspace"}`); rec.Code != tc.want {
			t.Fatalf("error %v = %d, want %d", tc.err, rec.Code, tc.want)
		}
	}

	// No identity: validation passes, then 401.
	noAuth := httptest.NewRecorder()
	h.Capture(noAuth, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"url":"https://example.com"}`)))
	if noAuth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized = %d", noAuth.Code)
	}
}

func TestCaptureHandler_Bulk(t *testing.T) {
	h := NewCaptureHandler(&fakeCapture{bulk: []services.BulkCaptureResult{
		{URL: "https://a", DocumentID: "d1", Status: "queued"},
		{URL: "https://b", Status: "rejected", Code: "PLAN_LIMIT", Error: "internal"},
	}})
	rec := captureRequest(t, h, h.CaptureBulk, `{"urls":["https://a","https://b"],"visibility":"workspace"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("bulk = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"queued":1`) || !strings.Contains(rec.Body.String(), `"rejected":1`) {
		t.Fatalf("body = %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "internal") || !strings.Contains(rec.Body.String(), "monthly upload limit") {
		t.Fatalf("plan-limit copy not applied: %s", rec.Body)
	}

	if rec := captureRequest(t, h, h.CaptureBulk, `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", rec.Code)
	}
	if rec := captureRequest(t, h, h.CaptureBulk, `{"urls":[]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty urls = %d", rec.Code)
	}
	bad := NewCaptureHandler(&fakeCapture{bulkErr: errors.New("bad batch")})
	if rec := captureRequest(t, bad, bad.CaptureBulk, `{"urls":["x"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk error = %d", rec.Code)
	}
}
