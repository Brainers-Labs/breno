package http

import (
	"context"
	"net/http"

	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func withIdentity(r *http.Request, orgID string) *http.Request {
	orgUUID, _ := uuid.Parse(orgID)
	reqCtx := &types.RequestContext{Identity: &types.Identity{OrganizationID: orgUUID, UserID: uuid.New()}}
	return r.WithContext(types.ToContext(r.Context(), reqCtx))
}

func withURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
