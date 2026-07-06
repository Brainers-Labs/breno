package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func doRequirePermission(t *testing.T, identity *types.Identity, resource, action string) int {
	t.Helper()
	m := &AuthMiddleware{}
	handler := m.RequirePermission(resource, action)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	if identity != nil {
		reqCtx := &types.RequestContext{Identity: identity}
		req = req.WithContext(types.ToContext(req.Context(), reqCtx))
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code
}

func TestRequirePermission_UnauthenticatedGets401(t *testing.T) {
	if code := doRequirePermission(t, nil, "documents", "read"); code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
}

func TestRequirePermission_MissingPermissionGets403(t *testing.T) {
	identity := &types.Identity{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{"users:read": {}},
	}
	if code := doRequirePermission(t, identity, "documents", "delete"); code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", code)
	}
}

func TestRequirePermission_ExactPermissionAllows(t *testing.T) {
	identity := &types.Identity{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{"documents:read": {}},
	}
	if code := doRequirePermission(t, identity, "documents", "read"); code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
}

func TestRequirePermission_WildcardAllows(t *testing.T) {
	identity := &types.Identity{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{"documents:*": {}},
	}
	if code := doRequirePermission(t, identity, "documents", "write"); code != http.StatusOK {
		t.Fatalf("expected 200 via wildcard, got %d", code)
	}
}

func TestRequirePermission_SuperAdminBypasses(t *testing.T) {
	identity := &types.Identity{
		UserID:       uuid.New(),
		IsSuperAdmin: true,
		Permissions:  map[string]struct{}{},
	}
	if code := doRequirePermission(t, identity, "system", "manage"); code != http.StatusOK {
		t.Fatalf("expected 200 for super admin, got %d", code)
	}
}

func TestRequirePermission_EmptyPermissionsGets403(t *testing.T) {
	identity := &types.Identity{
		UserID:      uuid.New(),
		Permissions: map[string]struct{}{},
	}
	if code := doRequirePermission(t, identity, "users", "read"); code != http.StatusForbidden {
		t.Fatalf("expected 403 for empty permission set, got %d", code)
	}
}
