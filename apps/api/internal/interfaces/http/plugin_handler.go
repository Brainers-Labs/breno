package http

import (
	"encoding/json"
	"net/http"

	"company-brain/api/internal/plugin/lifecycle"
	"company-brain/api/internal/plugin/manager"
	"company-brain/api/internal/shared/response"
	"github.com/go-chi/chi/v5"
)

type PluginHandler struct {
	manager *manager.PluginManager
}

func NewPluginHandler(m *manager.PluginManager) *PluginHandler {
	return &PluginHandler{manager: m}
}

func (h *PluginHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListPlugins)
	r.Post("/install", h.InstallPlugin)
	r.Post("/{name}/uninstall", h.UninstallPlugin)
	r.Post("/{name}/enable", h.EnablePlugin)
	r.Post("/{name}/disable", h.DisablePlugin)
}

func (h *PluginHandler) ListPlugins(w http.ResponseWriter, r *http.Request) {
	plugins := h.manager.GetRegistry().List()
	response.JSON(w, http.StatusOK, plugins, nil)
}

func (h *PluginHandler) InstallPlugin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	if err := h.manager.GetInstaller().Install(req.Path); err != nil {
		response.Error(w, http.StatusInternalServerError, "INSTALL_FAILED", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *PluginHandler) UninstallPlugin(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	h.manager.GetRegistry().Remove(name)
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *PluginHandler) EnablePlugin(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := lifecycle.EnablePlugin(h.manager.GetRegistry(), name); err != nil {
		response.Error(w, http.StatusBadRequest, "LIFECYCLE_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

func (h *PluginHandler) DisablePlugin(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := lifecycle.DisablePlugin(h.manager.GetRegistry(), name); err != nil {
		response.Error(w, http.StatusBadRequest, "LIFECYCLE_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}
