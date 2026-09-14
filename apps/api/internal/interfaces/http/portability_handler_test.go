package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/portability"
	"github.com/google/uuid"
)

func newTestPortabilityHandler() *PortabilityHandler {
	return NewPortabilityHandler(portability.NewService(nil, nil, nil, nil, nil, nil, nil))
}

func TestPortabilityHandler_Export_RequiresIdentity(t *testing.T) {
	h := newTestPortabilityHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/portability/export", nil)
	rec := httptest.NewRecorder()

	h.Export(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestPortabilityHandler_Import_RequiresIdentity(t *testing.T) {
	h := newTestPortabilityHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/portability/import", nil)
	rec := httptest.NewRecorder()

	h.Import(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestPortabilityHandler_Import_InvalidJSONBody(t *testing.T) {
	h := newTestPortabilityHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/portability/import", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.Import(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestPortabilityHandler_Share_RequiresIdentity(t *testing.T) {
	h := newTestPortabilityHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/portability/share", nil)
	rec := httptest.NewRecorder()

	h.Share(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestPortabilityHandler_Share_RequiresTargetOrgAndDocIDs(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"missing both", `{}`},
		{"missing target org", `{"doc_ids":["a"]}`},
		{"missing doc ids", `{"target_org_id":"org-1"}`},
		{"empty doc ids", `{"target_org_id":"org-1","doc_ids":[]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newTestPortabilityHandler()
			req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/portability/share", bytes.NewBufferString(c.body)), uuid.New())
			rec := httptest.NewRecorder()

			h.Share(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("case %s: expected 400, got %d", c.name, rec.Code)
			}
		})
	}
}

func TestPortabilityHandler_ExportZip_RequiresIdentity(t *testing.T) {
	h := newTestPortabilityHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/portability/export/zip", nil)
	rec := httptest.NewRecorder()

	h.ExportZip(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

