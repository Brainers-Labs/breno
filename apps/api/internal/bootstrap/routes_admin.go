package bootstrap

import (
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerAdminRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, adminHandler *dochttp.AdminHandler, zoomWebhookHandler *dochttp.ZoomWebhookHandler, complianceHandler *dochttp.ComplianceHandler, mcpTokenHandler *dochttp.MCPTokenHandler) {
	// Protected administration endpoints
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)

		r.Route("/users", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("users", "read"))
			r.Get("/", adminHandler.ListUsers)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("users", "write"))
				r.Post("/", adminHandler.InviteUser)
				r.Patch("/{id}", adminHandler.UpdateUserRole)
				r.Delete("/{id}", adminHandler.DeleteUser)
				r.Post("/{id}/transfer-ownership", adminHandler.TransferOwnership)
			})
		})

		r.Route("/providers", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("providers", "read"))
			r.Get("/", adminHandler.ListProviders)
			r.Get("/bindings", adminHandler.ListBindings)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("providers", "write"))
				r.Patch("/", adminHandler.UpdateProvider)
				r.Post("/", adminHandler.UpdateProvider)
				r.Delete("/{name}", adminHandler.DeleteProvider)
				r.Post("/{name}/test", adminHandler.TestProvider)
				r.Post("/test", adminHandler.TestProvider)
				r.Put("/bindings", adminHandler.SetBinding)
			})
		})

		r.Route("/settings", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("settings", "read"))
			r.Get("/", adminHandler.GetSettings)
			r.Get("/ai", adminHandler.GetAIConfig)
			r.Get("/zoom", zoomWebhookHandler.GetAccount)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("settings", "write"))
				r.Patch("/", adminHandler.UpdateSettings)
				r.Put("/zoom", zoomWebhookHandler.SetAccount)
				r.Put("/ai", adminHandler.UpdateAIConfig)
				r.Post("/ai/test", adminHandler.TestAIConnection)
			})
		})

		r.Route("/audit", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("audit", "read"))
			r.Get("/", adminHandler.ListAuditLogs)
			r.Get("/export", adminHandler.ExportAuditLogs)
		})

		// Compliance — GDPR DSR + audit export (H5.5), admin-gated.
		r.Route("/compliance", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("users", "write"))
			r.Get("/users/{id}/export", complianceHandler.ExportUser)
			r.Delete("/users/{id}", complianceHandler.EraseUser)
			r.Get("/audit-export", complianceHandler.ExportAuditLogs)
		})

		// API Keys — admin-level visibility over all org tokens.
		r.Route("/api-keys", func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("settings", "read"))
			r.Get("/", mcpTokenHandler.AdminListTokens)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware.RequirePermission("settings", "write"))
				r.Post("/", mcpTokenHandler.CreateToken)
				r.Delete("/{id}", mcpTokenHandler.AdminRevokeToken)
			})
		})
	})

}
