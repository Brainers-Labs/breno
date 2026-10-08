package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"company-brain/api/internal/connector/nango"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ProfileLookup returns the caller's email and name and the workspace name
// (shown in Nango's Connect UI).
type ProfileLookup func(ctx context.Context, userID, orgID uuid.UUID) (email, name, orgName string)

// Handler serves /api/v1/integrations.
type Handler struct {
	svc     *Service
	profile ProfileLookup
}

func NewHandler(svc *Service, profile ProfileLookup) *Handler {
	return &Handler{svc: svc, profile: profile}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.Catalog)
	r.Get("/providers", h.Providers)
	r.Post("/sync", h.Sync)
	r.Post("/{key}/connect", h.Connect)
	r.Get("/connections", h.ListConnections)
	r.Delete("/connections/{id}", h.Disconnect)
	r.Put("/connections/{id}/sync", h.SetSync)
	r.Post("/connections/{id}/sync-now", h.SyncNow)
	r.Post("/connections/{id}/reconnect", h.Reconnect)
	r.Get("/connections/{id}/activity", h.Activity)
}

// ListConnections lists the workspace's connected sources with their sync
// state, without calling Nango (part of the public token API).
func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	conns, err := h.svc.Connections(r.Context(), a.OrgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"connections": conns}, nil)
}

// Reconnect opens a Connect UI session that re-authorizes one existing
// connection in place (same connection, same row).
func (h *Handler) Reconnect(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := connID(w, r)
	if !ok {
		return
	}
	sess, err := h.svc.Reconnect(r.Context(), a, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, sess, nil)
}

// Activity lists a connection's recent sync jobs, log lines and health.
func (h *Handler) Activity(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := connID(w, r)
	if !ok {
		return
	}
	act, err := h.svc.Activity(r.Context(), a, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, act, nil)
}

func connID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid connection id", nil)
		return uuid.Nil, false
	}
	return id, true
}

// SetSync sets whether and how a connection syncs into knowledge.
func (h *Handler) SetSync(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := connID(w, r)
	if !ok {
		return
	}
	var in SyncInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return
	}
	info, err := h.svc.SetSync(r.Context(), a, id, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, info, nil)
}

// SyncNow starts a sync of one connection.
func (h *Handler) SyncNow(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, ok := connID(w, r)
	if !ok {
		return
	}
	job, err := h.svc.SyncNow(r.Context(), a, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusAccepted, job, nil)
}

func (h *Handler) actor(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return Actor{}, false
	}
	a := Actor{OrgID: rc.Identity.OrganizationID, UserID: rc.Identity.UserID}
	if len(rc.Identity.Roles) > 0 {
		a.Role = rc.Identity.Roles[0].Name
	}
	return a, true
}

func (h *Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	items, err := h.svc.Catalog(r.Context(), a.OrgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"integrations": items, "can_manage": canManage(a.Role)}, nil)
}

// Providers is the browsable catalog (Nango's provider list) with this
// workspace's status per app.
func (h *Handler) Providers(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	q, err := catalogQuery(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}
	res, err := h.svc.Providers(r.Context(), a.OrgID, q)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"providers": res.Providers, "source": res.Source, "nango_configured": res.NangoConfigured,
		"total": res.Total, "total_all": res.TotalAll, "ingests_all": res.IngestsCount,
		"offset": res.Offset, "limit": res.Limit, "next_offset": res.NextOffset,
		"can_manage": canManage(a.Role),
	}, nil)
}

func (h *Handler) Connect(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	if h.profile != nil {
		a.Email, a.Name, a.OrgName = h.profile(r.Context(), a.UserID, a.OrgID)
	}
	sess, err := h.svc.StartConnect(r.Context(), a, chi.URLParam(r, "key"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, sess, nil)
}

// Sync records connections made in the Connect UI (and notices removed
// ones). The web calls it when the Connect window closes.
func (h *Handler) Sync(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	conns, err := h.svc.Reconcile(r.Context(), a)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, conns, nil)
}

func (h *Handler) Disconnect(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid connection id", nil)
		return
	}
	// ?keep_items=true|false — default true: removing a connection never
	// deletes knowledge unless asked to.
	keep := true
	switch v := r.URL.Query().Get("keep_items"); v {
	case "", "true", "1":
	case "false", "0":
		keep = false
	default:
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "keep_items must be true or false", nil)
		return
	}
	n, err := h.svc.DisconnectWithItems(r.Context(), a, id, keep)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := map[string]any{"status": "disconnected", "keep_items": keep}
	if keep {
		out["items_kept"] = n
	} else {
		out["items_trashed"] = n
	}
	response.JSON(w, http.StatusOK, out, nil)
}

// catalogQuery reads ?q=&category=&status=&ingests=&popular=&limit=&offset=.
// Without limit every match is returned (older clients read the whole list).
func catalogQuery(r *http.Request) (CatalogQuery, error) {
	v := r.URL.Query()
	q := CatalogQuery{Q: v.Get("q"), Category: v.Get("category"), Status: v.Get("status"), Popular: v.Get("popular") == "true"}
	if len(q.Q) > 200 {
		return q, errors.New("q is too long")
	}
	switch q.Status {
	case "", "all", "connected", "available", "setup_required":
	default:
		return q, errors.New("status must be connected, available or setup_required")
	}
	switch v.Get("ingests") {
	case "":
	case "true":
		t := true
		q.Ingests = &t
	case "false":
		f := false
		q.Ingests = &f
	default:
		return q, errors.New("ingests must be true or false")
	}
	for _, p := range []struct {
		key string
		dst *int
		max int
	}{{"limit", &q.Limit, MaxCatalogPage}, {"offset", &q.Offset, 1 << 20}} {
		raw := v.Get(p.key)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > p.max {
			return q, fmt.Errorf("%s must be a number from 0 to %d", p.key, p.max)
		}
		*p.dst = n
	}
	return q, nil
}

func writeErr(w http.ResponseWriter, err error) {
	var apiErr *nango.APIError
	switch {
	case errors.Is(err, nango.ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "CONNECTIONS_NOT_CONFIGURED", "Connections aren't set up on this server yet.", nil)
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "NOT_AN_ADMIN", err.Error(), nil)
	case errors.Is(err, ErrUnknownIntegration):
		response.Error(w, http.StatusNotFound, "UNKNOWN_INTEGRATION", err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrNotSyncable):
		response.Error(w, http.StatusBadRequest, "NOT_SYNCABLE", err.Error(), nil)
	case errors.Is(err, ErrInvalid):
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
	case errors.Is(err, ErrSyncNotStarted):
		response.Error(w, http.StatusBadGateway, "SYNC_NOT_STARTED", err.Error(), nil)
	case errors.Is(err, ErrReconnectUnavailable):
		response.Error(w, http.StatusConflict, "RECONNECT_UNAVAILABLE", err.Error(), nil)
	case errors.Is(err, ErrConnectionUnusable):
		response.Error(w, http.StatusConflict, "CONNECTION_UNUSABLE", err.Error(), nil)
	case errors.As(err, &apiErr):
		response.Error(w, http.StatusBadGateway, "CONNECTIONS_UPSTREAM", "The connections service returned an error.", nil)
	default:
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not process the connection", nil)
	}
}

// PGAudit writes integration events to audit_logs.
type PGAudit struct{ pool Pool }

func NewPGAudit(pool Pool) *PGAudit { return &PGAudit{pool: pool} }

func (a *PGAudit) Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	body, _ := json.Marshal(details)
	// Periodic checks run without a person: recorded as the system.
	var user any = userID
	actor := userID.String()
	if userID == uuid.Nil {
		user, actor = nil, "system"
	}
	_, err := a.pool.Exec(ctx, `INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1,$2,$3,$4,'integration',$5,'success',$6)`, orgID, user, actor, act, resourceID, body)
	return err
}
