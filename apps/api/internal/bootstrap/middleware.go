package bootstrap

import (
	"time"

	"company-brain/api/internal/middleware"
	"company-brain/api/internal/observability/metrics"

	"github.com/go-chi/chi/v5"
)

func installMiddleware(r chi.Router) {
	// 14. Register Middleware in Explicit Order
	r.Use(middleware.RequestID)
	// Server span for every inbound request (10E) — outermost so the whole
	// request, including the metrics/logging wrappers below, joins one trace.
	r.Use(middleware.Tracing)
	r.Use(metrics.HTTPMiddleware)
	r.Use(middleware.CORS)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.RequestLogger)
	r.Use(middleware.Recovery)
	// Answers make several model calls (generate, critic, grounding audit),
	// which routinely approach 30s; they get a longer budget than CRUD.
	r.Use(middleware.TimeoutByPath(30*time.Second, 90*time.Second, "/api/v1/search/ask", "/api/v1/skills/teach",
		// MCP tools/call may run a full answer (ask_knowledge).
		"/api/v1/mcp/external", "/mcp",
		// Uploads may transcribe audio or OCR a scanned PDF synchronously.
		"/api/v1/documents/upload", "/api/v1/browsing/capture"))
	r.Use(middleware.ContentJSON)
}
