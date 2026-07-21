package http

import (
	"context"
	"net/http"

	"company-brain/api/internal/plugin/manifest"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// testManifest builds a minimal, valid PluginManifest for registry tests.
func testManifest(name string) manifest.PluginManifest {
	return manifest.PluginManifest{Name: name, Version: "0.0.1", Executable: name}
}

// withURLParam injects a chi URL param the way the router would, for
// handlers that read chi.URLParam(r, key) directly in tests.
func withURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// withIdentity attaches an authenticated, non-admin identity for orgID —
// the baseline shape every handler test builds on.
func withIdentity(r *http.Request, orgID uuid.UUID) *http.Request {
	reqCtx := &types.RequestContext{Identity: &types.Identity{OrganizationID: orgID, UserID: uuid.New()}}
	return r.WithContext(types.ToContext(r.Context(), reqCtx))
}

// withAdminIdentity attaches an identity carrying an org-admin role, for
// endpoints gated by isOrgAdmin.
func withAdminIdentity(r *http.Request, orgID uuid.UUID) *http.Request {
	reqCtx := &types.RequestContext{Identity: &types.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
		Roles:          []types.Role{{Name: "admin"}},
	}}
	return r.WithContext(types.ToContext(r.Context(), reqCtx))
}
