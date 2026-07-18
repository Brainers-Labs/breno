package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/server"
	"company-brain/api/internal/shared/response"
)

// tokenVerifier resolves an external bearer token to its org/user/scopes.
type tokenVerifier interface {
	VerifyToken(ctx context.Context, raw string) (*platform.MCPTokenIdentity, error)
}

// ExternalTransport is the endpoint external AI clients (Claude, IDEs, any MCP
// client) talk to. It authenticates with a long-lived sirmx_mcp_* bearer token
// — NOT the session JWT — and speaks stateless JSON-RPC over HTTP: one POST per
// message, JSON back. Every request builds a scoped session and an RLS-scoped
// context, so a token can only ever surface the single org it was minted for.
type ExternalTransport struct {
	mcpServer *server.Server
	verifier  tokenVerifier
}

func NewExternalTransport(s *server.Server, v tokenVerifier) *ExternalTransport {
	return &ExternalTransport{mcpServer: s, verifier: v}
}

// HandlePost serves one JSON-RPC message from an external client.
func (t *ExternalTransport) HandlePost(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" || raw == r.Header.Get("Authorization") {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "a Bearer sirmx_mcp token is required", nil)
		return
	}
	ident, err := t.verifier.VerifyToken(r.Context(), raw)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or revoked MCP token", nil)
		return
	}

	var msg protocol.JSONRPCMessage
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	// Scoped session for the server's allow-list, and the RLS org GUC for every
	// repository read underneath the tools — without WithOrgID the row-level
	// policies fail closed and every tool would return nothing.
	sess := server.NewScopedSession(ident.OrgID, ident.UserID, ident.Scopes)
	ctx := server.ContextWithSession(postgres.WithOrgID(r.Context(), ident.OrgID), sess)

	resp := t.mcpServer.HandleMessage(ctx, &msg)
	w.Header().Set("Content-Type", "application/json")
	if resp != nil {
		_ = json.NewEncoder(w).Encode(resp)
		return
	}
	// Notifications produce no response body.
	w.WriteHeader(http.StatusAccepted)
}

// HandleGet exists so clients probing the endpoint get a deliberate answer:
// this transport is POST-only (no server-initiated stream).
func (t *ExternalTransport) HandleGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "POST")
	response.Error(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST JSON-RPC messages to this endpoint", nil)
}
