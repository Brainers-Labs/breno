package push

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func userFromRequest(r *http.Request) (uuid.UUID, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return uuid.Nil, false
	}
	return reqCtx.Identity.UserID, true
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/", h.Register)
	r.Delete("/{token}", h.Unregister)
}

type registerRequest struct {
	Platform string `json:"platform"`
	Token    string `json:"token"`
}

// Register handles POST /devices: a mobile client's own device token,
// re-sent on every app launch so it stays the freshest one on file (and so a
// token that moved to a different account gets reassigned).
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	userID, ok := userFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", err.Error(), nil)
		return
	}
	platform := Platform(req.Platform)
	if !platform.Valid() || req.Token == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_DEVICE", "platform must be ios or android, and token is required", nil)
		return
	}
	if err := h.svc.RegisterDevice(r.Context(), userID, platform, req.Token); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"registered": true}, nil)
}

// Unregister handles DELETE /devices/{token} — called on sign-out, so a
// signed-out device stops receiving pushes for the account it just left.
func (h *Handler) Unregister(w http.ResponseWriter, r *http.Request) {
	userID, ok := userFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	token := chi.URLParam(r, "token")
	if token == "" {
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "token is required", nil)
		return
	}
	if err := h.svc.UnregisterDevice(r.Context(), userID, token); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{"unregistered": true}, nil)
}
