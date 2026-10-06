package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/shared/types"
)

func TestRequireManager(t *testing.T) {
	ok := RequireManager(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	cases := []struct {
		name string
		id   *types.Identity
		want int
	}{
		{"no identity", nil, http.StatusUnauthorized},
		{"owner", &types.Identity{Roles: []types.Role{{Name: "owner"}}}, http.StatusOK},
		{"super admin role", &types.Identity{Roles: []types.Role{{Name: "super_admin"}}}, http.StatusOK},
		{"admin", &types.Identity{Roles: []types.Role{{Name: "Admin"}}}, http.StatusOK},
		{"platform super admin", &types.Identity{IsSuperAdmin: true}, http.StatusOK},
		{"member", &types.Identity{Roles: []types.Role{{Name: "member"}}}, http.StatusForbidden},
		{"viewer", &types.Identity{Roles: []types.Role{{Name: "viewer"}}}, http.StatusForbidden},
		{"service account", &types.Identity{Roles: []types.Role{{Name: "Service Account"}}}, http.StatusForbidden},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		if c.id != nil {
			req = req.WithContext(types.ToContext(req.Context(), &types.RequestContext{Identity: c.id}))
		}
		rec := httptest.NewRecorder()
		ok.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
