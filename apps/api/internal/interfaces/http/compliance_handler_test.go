package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/compliance"
	"github.com/google/uuid"
)

func TestComplianceHandler_ExportUser_RequiresIdentity(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/compliance/users/x/export", nil), "id", uuid.New().String())
	rec := httptest.NewRecorder()

	h.ExportUser(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

// GDPR export/erasure is documented as admin-gated — a plain authenticated
// member of the org must not be able to export or erase another member's
// personal data, even though the service layer already keeps this org-scoped.
func TestComplianceHandler_ExportUser_RequiresOrgAdmin(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	orgID := uuid.New()
	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/compliance/users/x/export", nil), "id", uuid.New().String()),
		orgID,
	)
	rec := httptest.NewRecorder()

	h.ExportUser(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for a non-admin identity, got %d", rec.Code)
	}
}

func TestComplianceHandler_EraseUser_RequiresOrgAdmin(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	orgID := uuid.New()
	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/compliance/users/x", nil), "id", uuid.New().String()),
		orgID,
	)
	rec := httptest.NewRecorder()

	h.EraseUser(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for a non-admin identity, got %d", rec.Code)
	}
}

func TestComplianceHandler_ExportUser_InvalidUserIDIsBadRequest(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	orgID := uuid.New()
	req := withAdminIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/compliance/users/x/export", nil), "id", "not-a-uuid"),
		orgID,
	)
	rec := httptest.NewRecorder()

	h.ExportUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed user id, got %d", rec.Code)
	}
}
