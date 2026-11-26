package bootstrap

import (
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerBusinessRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, idempotency *middleware.Idempotency, knowledge dochttp.KnowledgeRoutes, graphHandler *dochttp.GraphHandler, decisionsHandler *dochttp.DecisionsHandler, searchHandler *dochttp.SearchHandler, usageHandler *dochttp.UsageHandler, trustHandler *dochttp.TrustHandler, eventHandler *dochttp.EventHandler) {
	// Business routes — all tenant-scoped, all require authentication.
	// Idempotency replays retried POSTs carrying an Idempotency-Key (H4.3).
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)
		r.Use(idempotency.Middleware)

		// Documents, quiz, hygiene, spaces, collections, processing —
		// with their permission guards (see dochttp.KnowledgeRoutes).
		knowledge.Mount(r)
	})

	// Graph, Search, Events — authenticated, rate-limited
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Use(rateLimiter.Limit)

		// Graph — Knowledge Graph Exploration APIs
		r.Route("/graph", func(r chi.Router) {
			graphHandler.RegisterRoutes(r, middleware.RequireManager)
			r.Get("/decisions/summary", decisionsHandler.Summary)
		})

		// Search — Semantic Search & RAG Retrieval
		r.Route("/search", func(r chi.Router) {
			searchHandler.RegisterRoutes(r)
		})

		// Usage metering export (H5.4)
		r.Get("/usage", usageHandler.GetUsage)
		// Per-member breakdown names individual teammates' usage, unlike
		// the org-aggregate endpoint above — restrict it the same way
		// the other new admin-only surfaces in this batch are (settings
		// read), rather than leaving it open to any authenticated member.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.RequirePermission("settings", "read"))
			r.Get("/usage/users", usageHandler.GetUsageByUser)
		})

		// Trust Layer & AI Observability
		r.Route("/trust", func(r chi.Router) {
			r.Get("/entity/{id}", trustHandler.GetEntityScore)
			r.Get("/conflicts", trustHandler.GetConflicts)
			r.Get("/provenance/{id}", trustHandler.GetProvenance)
			r.Get("/reasoning/{id}", trustHandler.GetReasoning)
			r.Get("/explain/{id}", trustHandler.GetExplain)
			r.Get("/alerts", trustHandler.GetAlerts)
			r.Post("/conflicts/{id}/resolve", trustHandler.ResolveConflict)
			r.Post("/comments", trustHandler.AddComment)
			r.Get("/comments", trustHandler.ListComments)
			r.Get("/metrics", trustHandler.GetMetrics)
		})

		// Events — Event-Driven Enterprise Nervous System (ENS)
		r.Route("/events", func(r chi.Router) {
			r.Get("/stream", eventHandler.ServeHTTPStream)
			r.Get("/replay", eventHandler.GetReplay)
			r.Post("/publish", eventHandler.PostPublish)
			r.Get("/trace/{correlation_id}", eventHandler.GetTrace)
			r.Get("/dlq", eventHandler.GetDLQ)
			r.Get("/triggers", eventHandler.GetTriggers)
			r.Post("/triggers", eventHandler.PostTrigger)
		})
	})

}
