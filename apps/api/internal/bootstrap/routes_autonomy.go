package bootstrap

import (
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

type routeRegistrar interface {
	RegisterRoutes(chi.Router)
}

func registerAutonomyRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, auditMw *middleware.AuditMiddleware, labels func(chi.Router), attentionHandler, bridgeHandler, skillsHandler, routinesHandler, approvalsHandler, integrationsHandler, mcpHandler, actionsHandler, commitmentHandler, pushHandler routeRegistrar) {
	// Attention & Autonomy Engine (Phase 2) — reuse capture flow, not new product surface.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/attention", func(r chi.Router) {
			attentionHandler.RegisterRoutes(r)
		})
	})

	// Sensitivity labels (Phase 3) — extends RBAC, does not replace it (arch §9).
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/labels", func(r chi.Router) {
			labels(r)
		})
	})

	// Context Bridge (Phase 4) — deliberate consented per-request (arch §5, §9)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("context_bridge"))
		r.Route("/context-bridge", func(r chi.Router) {
			bridgeHandler.RegisterRoutes(r)
		})
	})

	// Actions capability layer (Phase 6) — gated write-back (vision §6.5, arch §6, ladder 0-3)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(auditMw.For("action"))
		r.Route("/skills", func(r chi.Router) {
			skillsHandler.RegisterRoutes(r)
		})
		r.Route("/routines", func(r chi.Router) {
			routinesHandler.RegisterRoutes(r)
		})
		r.Route("/approvals", func(r chi.Router) {
			approvalsHandler.RegisterRoutes(r)
		})
		r.Route("/integrations", func(r chi.Router) {
			integrationsHandler.RegisterRoutes(r)
			r.Route("/mcp", func(r chi.Router) {
				mcpHandler.RegisterRoutes(r)
			})
		})
		r.Route("/actions", func(r chi.Router) {
			actionsHandler.RegisterRoutes(r)
		})
	})

	// Commitment Memory (Phase 5) — stored inside memory_records (vision §6.4)
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/commitments", func(r chi.Router) {
			commitmentHandler.RegisterRoutes(r)
		})
	})

	// Device registry for mobile push (Phase 5 remainder) — the token
	// belongs to whoever is signed in, not a workspace.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/devices", func(r chi.Router) {
			pushHandler.RegisterRoutes(r)
		})
	})

}
