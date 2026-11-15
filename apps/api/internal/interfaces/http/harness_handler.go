package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"company-brain/api/internal/harness"
	"company-brain/api/internal/shared/response"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// HarnessHandler is the control-plane surface for employee sessions: launch,
// inspect, stream events and cancel. The runtime adapter is optional; when it
// is not configured the launch endpoint says so instead of pretending.
type HarnessHandler struct {
	Store    *harness.PGStore
	Launcher harness.Adapter
	Log      *slog.Logger
}

func NewHarnessHandler(store *harness.PGStore, launcher harness.Adapter, log *slog.Logger) *HarnessHandler {
	return &HarnessHandler{Store: store, Launcher: launcher, Log: log}
}

func (h *HarnessHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Start)
	r.Get("/{id}", h.Get)
	r.Get("/{id}/events", h.Events)
	r.Post("/{id}/cancel", h.Cancel)
}

type startSessionRequest struct {
	Task            string     `json:"task"`
	EmployeeID      *uuid.UUID `json:"employee_id"`
	EmployeeVersion *int       `json:"employee_version"`
	ModelProvider   string     `json:"model_provider"`
	Model           string     `json:"model"`
	BudgetCoins     int        `json:"budget_coins"`
	Harness         string     `json:"harness"`
}

func (h *HarnessHandler) Start(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if workspaceRole(r) == "viewer" {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", "viewers cannot launch employees", nil)
		return
	}
	if h.Launcher == nil {
		response.Error(w, http.StatusServiceUnavailable, "HARNESS_NOT_CONFIGURED",
			"the coding runtime is not configured (set OPENCODE_URL)", nil)
		return
	}
	var req startSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session payload", nil)
		return
	}
	if strings.TrimSpace(req.Task) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "task is required", nil)
		return
	}
	if req.Harness == "" {
		req.Harness = "opencode"
	}
	if req.Harness != "opencode" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "only the opencode runtime is configured", nil)
		return
	}
	if req.BudgetCoins < 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "budget cannot be negative", nil)
		return
	}
	s, err := h.Launcher.Start(r.Context(), harness.StartRequest{
		OrgID:           id.OrganizationID,
		EmployeeID:      req.EmployeeID,
		EmployeeVersion: req.EmployeeVersion,
		CreatedBy:       &id.UserID,
		Harness:         req.Harness,
		HarnessVersion:  "2.3.0",
		Task:            req.Task,
		ModelProvider:   req.ModelProvider,
		Model:           req.Model,
		BudgetCoins:     req.BudgetCoins,
	})
	if err != nil {
		h.log().Error("harness: start session failed", "error", err)
		response.Error(w, http.StatusBadGateway, "HARNESS_START_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, s, nil)
}

func (h *HarnessHandler) List(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	sessions, err := h.Store.ListSessions(r.Context(), id.OrganizationID, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "HARNESS_LIST_FAILED", "could not list sessions", nil)
		return
	}
	response.JSON(w, http.StatusOK, sessions, nil)
}

func (h *HarnessHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session id", nil)
		return
	}
	s, err := h.Store.GetSession(r.Context(), id.OrganizationID, sessionID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "session not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, s, nil)
}

func (h *HarnessHandler) Events(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session id", nil)
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after_seq"), 10, 64)
	events, err := h.Store.Events(r.Context(), id.OrganizationID, sessionID, after)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "session not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, events, nil)
}

func (h *HarnessHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := identity(r)
	if id == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return
	}
	if h.Launcher == nil {
		response.Error(w, http.StatusServiceUnavailable, "HARNESS_NOT_CONFIGURED", "the coding runtime is not configured", nil)
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session id", nil)
		return
	}
	if err := h.Launcher.Cancel(r.Context(), id.OrganizationID, sessionID); err != nil {
		response.Error(w, http.StatusBadRequest, "HARNESS_CANCEL_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"cancelled": true}, nil)
}

func (h *HarnessHandler) log() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}
