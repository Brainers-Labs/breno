package bootstrap

import (
	"net/http"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"
	mcpRegistry "company-brain/api/internal/interfaces/mcp/registry"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func mountRootRoutes(r chi.Router, rateLimiter *middleware.RateLimiter, pg *postgres.Client, apiBaseURL, frontendURL string, mcpHTTP http.Handler, mcpReg *mcpRegistry.ToolRegistry) (*platform.OAuthService, *dochttp.OAuthHandler) {
	// OAuth 2.1 authorization server for remote MCP clients (Claude.ai /
	// Claude Desktop custom connectors, ChatGPT connectors) — MCP authorization
	// spec 2025-06-18. Served at the API root, not under /api/v1: the issuer is
	// API_BASE_URL and the protected resource is API_BASE_URL/mcp. The
	// metadata is public; register/authorize/token/revoke are pre-auth
	// surfaces, so each is IP-limited like login (registration hardest).
	// Access tokens are ordinary sirmx_mcp_* rows, so the MCP transport's
	// token verification applies unchanged.
	oauthSvc := platform.NewOAuthService(pg, platform.NewOAuthConfig(apiBaseURL, frontendURL))
	oauthHandler := dochttp.NewOAuthHandler(oauthSvc)
	r.Get("/.well-known/oauth-protected-resource", oauthHandler.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-protected-resource"+oauthSvc.Config().ResourcePath(), oauthHandler.ProtectedResourceMetadata)
	r.Get("/.well-known/oauth-authorization-server", oauthHandler.AuthorizationServerMetadata)
	// Unauthenticated MCP discovery for external registries: the live
	// protocol versions, both MCP endpoints, the auth methods and the
	// registered tool/prompt/resource names.
	r.Get("/.well-known/mcp", dochttp.NewMCPDiscoveryHandler(apiBaseURL, oauthSvc.Config().Resource, mcpReg, mcpTools.ResourceTemplates).ServeHTTP)
	r.Route("/oauth", func(r chi.Router) {
		r.With(rateLimiter.LimitAuth(20, time.Hour)).Post("/register", oauthHandler.Register)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Get("/authorize", oauthHandler.Authorize)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Post("/token", oauthHandler.Token)
		r.With(rateLimiter.LimitAuth(60, time.Minute)).Post("/revoke", oauthHandler.Revoke)
	})

	// MCP endpoint at the API root — the protected resource the OAuth
	// metadata advertises (<API_BASE_URL>/mcp). Same handler as
	// /api/v1/mcp/external; token-authenticated, so outside the session
	// middleware and IP-limited like the other pre-auth surfaces.
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Handle("/mcp", mcpHTTP)
	})

	return oauthSvc, oauthHandler
}
