package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"company-brain/api/internal/application/platform"
	dochttp "company-brain/api/internal/interfaces/http"
	mcpRegistry "company-brain/api/internal/interfaces/mcp/registry"
	mcpServer "company-brain/api/internal/interfaces/mcp/server"
	mcpTransport "company-brain/api/internal/interfaces/mcp/transport"
	"company-brain/api/internal/middleware"

	"github.com/google/uuid"
)

type mcpSubsystem struct {
	reg          *mcpRegistry.ToolRegistry
	srv          *mcpServer.Server
	sse          *mcpTransport.SSETransport
	tokenSvc     *platform.MCPTokenService
	tokenHandler *dochttp.MCPTokenHandler
	streamable   *mcpTransport.StreamableHTTP
}

func initMCPSubsystem(container *Container, log *slog.Logger, authMiddleware *middleware.AuthMiddleware, rateLimiter *middleware.RateLimiter, auditSvc *platform.AuditService, frontendURL, apiBaseURL string) *mcpSubsystem {
	// Initialize MCP Subsystem
	mcpReg := mcpRegistry.NewToolRegistry()
	// Only real, workspace-scoped tools are registered (RegisterKnowledgeTools,
	// below, once their services exist); nothing simulated is reachable from
	// any MCP transport.

	mcpSrv := mcpServer.NewServer(mcpReg, log)
	mcpSSETransport := mcpTransport.NewSSETransport(mcpSrv)
	// External AI access (PE Phase D): long-lived scoped tokens + a stateless
	// HTTP JSON-RPC endpoint outside the session-JWT middleware.
	mcpTokenSvc := platform.NewMCPTokenService(container.PG)
	// Public REST API: the same personal access tokens work on the routes in
	// middleware.PublicAPIRoutes (scope-checked, rate-limited per token and
	// per IP, write/export calls audit-logged); every other route refuses them.
	authMiddleware.SetAPITokens(middleware.APITokenConfig{
		Verify: func(ctx context.Context, raw string) (uuid.UUID, uuid.UUID, []string, error) {
			id, err := mcpTokenSvc.VerifyToken(ctx, raw)
			if err != nil {
				return uuid.Nil, uuid.Nil, nil, err
			}
			return id.OrgID, id.UserID, id.Scopes, nil
		},
		Limiter: rateLimiter,
		Audit:   auditSvc,
	})
	mcpTokenHandler := dochttp.NewMCPTokenHandler(mcpTokenSvc)
	// Streamable HTTP MCP endpoint (mounted at /mcp and /api/v1/mcp/external).
	// Session ids are HMAC-signed and self-validating, and ended sessions are
	// shared through Redis, so any replica serves any request (no sticky
	// sessions). The signing secret is MCP_SESSION_SECRET, else derived from
	// JWT_SECRET, both shared by every replica.
	mcpSessionSecret := os.Getenv("MCP_SESSION_SECRET")
	if mcpSessionSecret == "" {
		mcpSessionSecret = os.Getenv("JWT_SECRET")
	}
	if mcpSessionSecret == "" {
		log.Warn("MCP sessions signed with a per-process key: set MCP_SESSION_SECRET (or JWT_SECRET) when running more than one replica")
	}
	mcpOrigins := []string{frontendURL, apiBaseURL}
	for _, o := range strings.Split(os.Getenv("MCP_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			mcpOrigins = append(mcpOrigins, o)
		}
	}
	mcpHTTP := mcpTransport.NewStreamableHTTP(mcpSrv, mcpTokenSvc, mcpTransport.StreamableOptions{
		Codec:               mcpTransport.NewSessionCodec([]byte(mcpSessionSecret), 24*time.Hour),
		Ender:               mcpTransport.NewRedisSessionEnder(container.Redis.Client),
		AllowedOrigins:      mcpOrigins,
		ResourceMetadataURL: strings.TrimRight(apiBaseURL, "/") + "/.well-known/oauth-protected-resource",
		Log:                 log,
	})

	return &mcpSubsystem{
		reg: mcpReg, srv: mcpSrv, sse: mcpSSETransport,
		tokenSvc: mcpTokenSvc, tokenHandler: mcpTokenHandler, streamable: mcpHTTP,
	}
}
