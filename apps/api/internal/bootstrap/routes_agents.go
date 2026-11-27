package bootstrap

import (
	"company-brain/api/internal/apidocs"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerAgentRuntimeRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, agentDefsHandler, agentHandler, harnessHandler, pluginHandler, policyHandler routeRegistrar) {
	// Agent Runtime
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		// Governed agent definitions (ADR-013).
		r.Route("/agents/definitions", func(r chi.Router) {
			agentDefsHandler.RegisterRoutes(r)
		})
		r.Route("/agents", func(r chi.Router) {
			agentHandler.RegisterRoutes(r)
		})
		// Employee sessions (C0): launch, inspect, stream, cancel.
		r.Route("/harness/sessions", func(r chi.Router) {
			r.Use(rateLimiter.Limit)
			harnessHandler.RegisterRoutes(r)
		})
	})

	// Plugins Subsystem — installing/enabling code is a privileged admin
	// operation; require authentication and system:manage.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Use(authMiddleware.RequirePermission("system", "manage"))
		r.Route("/plugins", func(r chi.Router) {
			pluginHandler.RegisterRoutes(r)
		})
	})

	// Governance Subsystem — the policy control plane must not be
	// editable anonymously; require authentication and system:manage.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Use(authMiddleware.RequirePermission("governance", "manage"))
		r.Route("/governance/policies", func(r chi.Router) {
			policyHandler.RegisterRoutes(r)
		})
	})

	r.Get("/openapi.json", apidocs.Handler())

}
