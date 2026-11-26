package bootstrap

import (
	"time"

	"company-brain/api/internal/application/platform"
	dochttp "company-brain/api/internal/interfaces/http"
	mcpTransport "company-brain/api/internal/interfaces/mcp/transport"
	"company-brain/api/internal/middleware"

	"github.com/go-chi/chi/v5"
)

func registerMCPOAuthRoutes(r chi.Router, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, auditMw *middleware.AuditMiddleware, mcpSSETransport *mcpTransport.SSETransport, mcpHTTP *mcpTransport.StreamableHTTP, mcpTokenSvc *platform.MCPTokenService, mcpTokenHandler *dochttp.MCPTokenHandler, oauthHandler *dochttp.OAuthHandler, browsingHandler *dochttp.BrowsingHandler) {
	// MCP server — authenticated so tool execution runs as the caller's
	// real tenant/user (the transport reads identity from the request
	// context), never an anonymous hardcoded org.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/mcp", func(r chi.Router) {
			mcpSSETransport.RegisterRoutes(r)
			// External-access token management (session-authenticated: the
			// owner mints/revokes tokens from the app, not with a token).
			// Audited: minting/revoking external credentials is sensitive.
			r.Get("/tokens", mcpTokenHandler.ListTokens)
			r.With(auditMw.For("mcp_token")).Post("/tokens", mcpTokenHandler.CreateToken)
			r.With(auditMw.For("mcp_token")).Delete("/tokens/{id}", mcpTokenHandler.RevokeToken)
		})
	})

	// The external MCP endpoint authenticates with its own bearer tokens
	// (sirmx_mcp_*), so it deliberately sits OUTSIDE the session middleware.
	// It gets the IP-based limiter (the same one guarding login), NOT the
	// identity-based Limit — there is no session identity here, so Limit would
	// no-op. This is the unauthenticated-until-verified surface, so it must be
	// throttled to deny a free channel for token guessing or abuse.
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Post("/mcp/external", mcpHTTP.HandlePost)
		r.Get("/mcp/external", mcpHTTP.HandleGet)
		r.Delete("/mcp/external", mcpHTTP.HandleDelete)
	})

	// OAuth consent + authorized-apps management (session-authenticated;
	// the web BFF calls these with the user's session). Approving issues a
	// one-time code; both decisions and grant revocations are audited by
	// the OAuth service itself.
	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.Authenticate)
		r.Route("/oauth", func(r chi.Router) {
			r.Get("/consent", oauthHandler.GetConsent)
			r.Post("/consent", oauthHandler.DecideConsent)
			r.Get("/grants", oauthHandler.ListGrants)
			r.Delete("/grants/{id}", oauthHandler.RevokeGrant)
		})
	})

	// Augmented Browsing (PE audit items 5-6): the browser extension
	// authenticates with the same sirmx_mcp_* token model as the MCP
	// endpoint above (not the session JWT — a browser extension is a
	// separate, less-trusted client), so it sits outside the session
	// middleware the same way. Gated off per-org by the
	// augmented_browsing feature flag until a privacy policy is
	// published (BrowsingHandler.Match).
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.LimitAuth(120, time.Minute))
		r.Use(dochttp.RequireExtensionToken(dochttp.NewMCPBrowsingVerifier(mcpTokenSvc)))
		r.Post("/browsing/match", browsingHandler.Match)
		r.Post("/browsing/capture", browsingHandler.Capture)
	})
}
