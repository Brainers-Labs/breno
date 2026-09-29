package mcpgateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler serves /integrations/mcp.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/servers", h.Add)
	r.Post("/servers/{id}/refresh", h.Refresh)
	r.Delete("/servers/{id}", h.Remove)
	r.Patch("/tools/{id}", h.SetTool)
}

func actor(w http.ResponseWriter, r *http.Request) (Actor, bool) {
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

func idParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid id", nil)
		return uuid.Nil, false
	}
	return id, true
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "NOT_AN_ADMIN", err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "not found", nil)
	case errors.Is(err, ErrInvalid):
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
	default:
		// Talking to the server failed: the message is ours (see client.go),
		// never the server's raw body.
		response.Error(w, http.StatusBadGateway, "MCP_SERVER_ERROR", err.Error(), nil)
	}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	servers, err := h.svc.List(r.Context(), a.OrgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"servers": servers, "can_manage": a.canManage()}, nil)
}

func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	var in AddInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return
	}
	srv, err := h.svc.AddServer(r.Context(), a, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusCreated, srv, nil)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	srv, res, err := h.svc.Refresh(r.Context(), a, id)
	if err != nil && srv == nil {
		writeErr(w, err)
		return
	}
	// A server that couldn't be reached still comes back, with its error.
	response.JSON(w, http.StatusOK, map[string]any{"server": srv, "changes": res}, nil)
}

func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	if err := h.svc.RemoveServer(r.Context(), a, id); err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"status": "removed"}, nil)
}

func (h *Handler) SetTool(w http.ResponseWriter, r *http.Request) {
	a, ok := actor(w, r)
	if !ok {
		return
	}
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Enabled *bool  `json:"enabled"`
		Risk    string `json:"risk"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.Enabled == nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "enabled is required", nil)
		return
	}
	t, err := h.svc.SetTool(r.Context(), a, id, *in.Enabled, in.Risk)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.JSON(w, http.StatusOK, t, nil)
}

// PGAudit writes gateway events to audit_logs.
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
		VALUES ($1,$2,$3,$4,'mcp_server',$5,'success',$6)`, orgID, user, actor, act, resourceID, body)
	return err
}
