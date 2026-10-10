package interfaces

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes mounts /connectors on r (already authenticated). Any member
// may list connectors and read their status (catalog, health, logs,
// metrics, jobs); creating, configuring, credentials, syncing, testing,
// OAuth connect, disconnecting and deleting go through manage
// (middleware.RequireManager) — sources are managed by workspace managers.
func (h *ConnectorHandler) RegisterRoutes(r chi.Router, manage func(http.Handler) http.Handler) {
	r.Get("/catalog", h.GetCatalog)
	r.Get("/", h.ListConnectors)
	r.Get("/{id}/logs", h.GetLogs)
	r.Get("/{id}/health", h.GetHealth)
	r.Get("/{id}/metrics", h.GetMetrics)
	r.Get("/{id}/jobs", h.GetJobs)

	r.Group(func(r chi.Router) {
		r.Use(manage)
		r.Post("/", h.CreateConnector)
		r.Patch("/{id}", h.UpdateConnector)
		r.Delete("/{id}", h.DeleteConnector)
		r.Post("/{id}/sync", h.TriggerSync)
		r.Post("/{id}/disconnect", h.Disconnect)
		r.Post("/{id}/test", h.TestConnection)
		r.Post("/{id}/credentials", h.SaveCredential)
		r.Get("/{id}/config", h.GetConfiguration)
		r.Put("/{id}/config", h.SaveConfiguration)
		r.Get("/oauth/{provider}/authorize", h.Authorize)
	})
}
