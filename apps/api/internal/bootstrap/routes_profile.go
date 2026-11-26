package bootstrap

import (
	dochttp "company-brain/api/internal/interfaces/http"
	memoryHttp "company-brain/api/internal/intelligence/memory/interfaces/http"
	"company-brain/api/internal/middleware"
	workspacesecurityPkg "company-brain/api/internal/workspacesecurity"

	"github.com/go-chi/chi/v5"
)

func registerProfileAndCalendarRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, auditMw *middleware.AuditMiddleware, calendarHandler *dochttp.CalendarHandler, briefingHandler *dochttp.BriefingHandler, scimHandler *dochttp.SCIMHandler, adminHandler *dochttp.AdminHandler, portabilityHandler *dochttp.PortabilityHandler, securityHandler *workspacesecurityPkg.Handler, memoryHandler *memoryHttp.MemoryHandler) {
	// P2 Calendar & Events API
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/calendar", func(r chi.Router) {
			r.Get("/events/today", calendarHandler.ListToday)
			r.Get("/events", calendarHandler.ListRange)
			r.Post("/events", calendarHandler.Create)
			r.Get("/events/{id}", calendarHandler.Get)
			r.Delete("/events/{id}", calendarHandler.Delete)
		})
	})

	// P2 Assistant Daily Briefing
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/assistant/briefing", func(r chi.Router) {
			r.Get("/today", briefingHandler.GetToday)
			r.Post("/refresh", briefingHandler.Refresh)
		})
	})

	// SCIM 2.0 provisioning — authenticated, admin-only, org-scoped.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Use(authMiddleware.RequirePermission("users", "write"))
		r.Route("/scim/v2", func(r chi.Router) {
			scimHandler.RegisterRoutes(r)
		})
	})

	// Current-user profile — any authenticated user, no admin permission.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Get("/me", adminHandler.GetMe)
		r.Put("/me", adminHandler.UpdateMe)
		r.Post("/me/onboarding-complete", adminHandler.CompleteOnboarding)
		r.Post("/me/card-tour-complete", adminHandler.CompleteCardTour)
		// "Download my data": the caller's own knowledge plus their account
		// data, as an async job they poll and download from /knowledge/exports
		// like any other. Only the creation is a /me route — reading the job
		// back is the same endpoint the export list already is.
		r.With(auditMw.For("knowledge")).Post("/me/data-export", portabilityHandler.DataExport)
		// Deleting the account is self-service and terminal: it takes a
		// typed email (and a second factor, when one is set) and erases
		// everything that is the person's, leaving the workspaces they
		// were in with their knowledge intact and unattributed.
		r.Get("/me/deletion", securityHandler.AccountDeletionPreview)
		r.With(auditMw.For("account")).Delete("/me", securityHandler.DeleteAccount)
	})

	// Memory Engine
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/intelligence/memory", func(r chi.Router) {
			memoryHandler.RegisterRoutes(r)
		})
	})

}
