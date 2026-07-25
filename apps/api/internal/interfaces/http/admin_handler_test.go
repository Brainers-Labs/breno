package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
)

func newTestAdminHandler() *AdminHandler {
	return NewAdminHandler(
		platform.NewUserService(nil, nil),
		platform.NewProviderService(nil, nil),
		platform.NewSettingsService(nil),
		platform.NewAuditService(nil),
	)
}

// Role/permission gating for these endpoints (users:write, providers:write,
// settings:write, audit:read, ...) is enforced by router-level
// RequirePermission in bootstrap.go, the same pattern confirmed for
// ComplianceHandler — not tested again here per-method; these tests cover
// the handler's own identity check and input validation.

func TestAdminHandler_GetMe_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	rec := httptest.NewRecorder()

	h.GetMe(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_UpdateMe_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPut, "/api/v1/me", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateMe(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAdminHandler_ListUsers_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	rec := httptest.NewRecorder()

	h.ListUsers(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_InviteUser_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.InviteUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAdminHandler_UpdateUserRole_InvalidTargetID(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodPatch, "/api/v1/users/x", bytes.NewBufferString(`{"role":"admin"}`)), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateUserRole(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed target user id, got %d", rec.Code)
	}
}

func TestAdminHandler_DeleteUser_InvalidTargetID(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/users/x", nil), "id", "not-a-uuid"), uuid.New())
	rec := httptest.NewRecorder()

	h.DeleteUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed target user id, got %d", rec.Code)
	}
}

func TestAdminHandler_ListProviders_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	rec := httptest.NewRecorder()

	h.ListProviders(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_UpdateProvider_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPatch, "/api/v1/providers", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateProvider(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAdminHandler_TestProvider_NoKeyProvidedOrStored(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/api/v1/providers/test", bytes.NewBufferString(`{}`)), uuid.New())
	rec := httptest.NewRecorder()

	h.TestProvider(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 when no key is provided or stored, got %d", rec.Code)
	}
}

func TestAdminHandler_ListBindings_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers/bindings", nil)
	rec := httptest.NewRecorder()

	h.ListBindings(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_SetBinding_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPut, "/api/v1/providers/bindings", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.SetBinding(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAdminHandler_GetSettings_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	rec := httptest.NewRecorder()

	h.GetSettings(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_UpdateSettings_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPatch, "/api/v1/settings", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateSettings(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestAdminHandler_GetAIConfig_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/settings/ai", nil)
	rec := httptest.NewRecorder()

	h.GetAIConfig(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_UpdateAIConfig_InvalidJSONBody(t *testing.T) {
	h := newTestAdminHandler()
	req := withIdentity(httptest.NewRequest(http.MethodPut, "/api/v1/settings/ai", bytes.NewBufferString("{not json")), uuid.New())
	rec := httptest.NewRecorder()

	h.UpdateAIConfig(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

// TestAIConnection with an empty key unconditionally calls
// settingsSvc.GetOrgSettings to check for a stored one (unlike TestProvider,
// which only does that lookup when a provider_name is given) — so unlike
// TestProvider's equivalent case, this can't be exercised without a real
// Postgres pool; not tested here for the same reason quiz_handler's
// GetSharedQuiz isn't (see quiz_handler_test.go).

func TestAdminHandler_ListAuditLogs_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit", nil)
	rec := httptest.NewRecorder()

	h.ListAuditLogs(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestAdminHandler_ExportAuditLogs_RequiresIdentity(t *testing.T) {
	h := newTestAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit/export", nil)
	rec := httptest.NewRecorder()

	h.ExportAuditLogs(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestParseAuditParams_Defaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit", nil)
	p := parseAuditParams(req)

	// Default page=1, per_page=25 → offset=0, limit=25
	if p.Limit != 25 {
		t.Errorf("expected limit=25 default, got %d", p.Limit)
	}
	if p.Search != "" {
		t.Errorf("expected empty search default, got %q", p.Search)
	}
	if p.Offset != 0 {
		t.Errorf("expected offset=0 default, got %d", p.Offset)
	}
}

func TestParseAuditParams_WithFilters(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit?page=3&per_page=50&search=deploy&outcome=failure&date_from=2026-01-01&date_to=2026-06-30", nil)
	p := parseAuditParams(req)

	if p.Limit != 50 {
		t.Errorf("expected limit=50, got %d", p.Limit)
	}
	if p.Search != "deploy" {
		t.Errorf("expected search='deploy', got %q", p.Search)
	}
	if p.Outcome != "failure" {
		t.Errorf("expected outcome='failure', got %q", p.Outcome)
	}
	if p.DateFrom != "2026-01-01" {
		t.Errorf("expected date_from='2026-01-01', got %q", p.DateFrom)
	}
	if p.DateTo != "2026-06-30" {
		t.Errorf("expected date_to='2026-06-30', got %q", p.DateTo)
	}
	// page=3, per_page=50 → offset = (3-1)*50 = 100
	if p.Offset != 100 {
		t.Errorf("expected offset=100 for page=3,per_page=50, got %d", p.Offset)
	}
}

func TestParseAuditParams_CapsPerPage(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit?per_page=500", nil)
	p := parseAuditParams(req)

	if p.Limit != 25 {
		t.Errorf("expected limit capped at 25, got %d", p.Limit)
	}
}
