package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/compliance"
	"github.com/google/uuid"
)

// GDPR export/erasure has no inline role check in this handler — access
// control for /compliance/* is enforced by router-level
// RequirePermission("users", "write") in bootstrap.go, the same pattern
// used for /users, /providers, /settings, and /audit. That's a genuine,
// per-permission RBAC grant (user_roles -> role_policies -> policies ->
// policy_permissions -> permissions, with explicit deny-overrides-allow —
// see AuthMiddleware.loadPermissions), not necessarily tied to a role
// literally named "admin". An earlier version of this handler added an
// inline isOrgAdmin() role-name check here, which was reverted: it didn't
// close a real gap (the router already gated this) and it would have
// wrongly blocked any custom role granted users:write without being named
// admin/owner/etc. — undermining the platform's own permission system.

func TestComplianceHandler_ExportUser_RequiresIdentity(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	req := withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/compliance/users/x/export", nil), "id", uuid.New().String())
	rec := httptest.NewRecorder()

	h.ExportUser(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestComplianceHandler_EraseUser_RequiresIdentity(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	req := withURLParam(httptest.NewRequest(http.MethodDelete, "/api/v1/compliance/users/x", nil), "id", uuid.New().String())
	rec := httptest.NewRecorder()

	h.EraseUser(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestComplianceHandler_ExportUser_InvalidUserIDIsBadRequest(t *testing.T) {
	h := NewComplianceHandler(compliance.NewService(nil))
	orgID := uuid.New()
	req := withIdentity(
		withURLParam(httptest.NewRequest(http.MethodGet, "/api/v1/compliance/users/x/export", nil), "id", "not-a-uuid"),
		orgID,
	)
	rec := httptest.NewRecorder()

	h.ExportUser(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a malformed user id, got %d", rec.Code)
	}
}
