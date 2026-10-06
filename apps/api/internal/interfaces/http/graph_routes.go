package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes mounts the graph API on r (already authenticated). Reads
// and body-carrying reads (search, query) are open to every member; merge
// decisions, relationship approvals and discovery runs change the graph for
// the whole workspace and go through manage (middleware.RequireManager).
func (h *GraphHandler) RegisterRoutes(r chi.Router, manage func(http.Handler) http.Handler) {
	r.Get("/", h.GetGraph)
	r.Get("/nodes", h.GetNodes)
	r.Get("/edges", h.GetEdges)
	r.Get("/node/{id}", h.GetNodeByID)
	r.Get("/node/{id}/relationships", h.GetNodeRelationships)
	r.Get("/node/{id}/evidence", h.GetNodeEvidence)
	r.Get("/document/{id}/entities", h.GetDocumentEntities)
	r.Post("/search", h.Search)
	r.Get("/statistics", h.GetStatistics)
	r.Get("/distribution", h.GetEntityDistribution)
	r.Get("/subgraph", h.GetSubgraph)
	r.Get("/diff", h.GetGraphDiff)
	r.Get("/blast-radius/{id}", h.GetBlastRadius)
	r.Get("/gds/metrics", h.GetGDSRunMetrics)
	r.Get("/health", h.GetGraphHealth)
	r.Get("/health/history", h.GetGraphHealthHistory)
	r.Post("/query", h.QuerySemanticGraph)
	r.Get("/path", h.GetNodePath)
	r.Get("/timeline/{id}", h.GetTemporalTimeline)
	r.Get("/relationships/as-of", h.GetRelationshipsAsOf)
	r.Get("/merge-candidates", h.ListMergeCandidates)
	r.With(manage).Post("/merge-candidates/{id}/{decision}", h.DecideMergeCandidate)
	r.With(manage).Post("/discovery/run", h.RunDiscovery)
	r.Get("/relationship-candidates", h.ListRelationshipCandidates)
	r.With(manage).Post("/relationship-candidates/{id}/{decision}", h.DecideRelationshipCandidate)
}
