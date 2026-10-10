package transport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/server"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// identity extracts the authenticated org/user from the request context. The
// MCP routes sit behind the auth middleware, so a missing identity is a
// programming/wiring error rather than a normal path — callers should reject
// the request when ok is false rather than fall back to a shared tenant.
func identity(r *http.Request) (orgID, userID uuid.UUID, ok bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil || reqCtx.Identity.OrganizationID == uuid.Nil {
		return uuid.Nil, uuid.Nil, false
	}
	return reqCtx.Identity.OrganizationID, reqCtx.Identity.UserID, true
}

// internalSession is the session for a signed-in user (session JWT): it has
// no token scopes, so it acts with the user's own permissions over the same
// real, allow-listed tools external tokens use — never anything simulated.
// The user's role ids come from the authenticated identity.
func internalSession(r *http.Request, orgID, userID uuid.UUID) *server.Session {
	sess := server.NewSession(orgID, userID)
	if reqCtx := types.FromContext(r.Context()); reqCtx != nil && reqCtx.Identity != nil {
		var roles []uuid.UUID
		for _, ro := range reqCtx.Identity.Roles {
			if ro.ID != uuid.Nil {
				roles = append(roles, ro.ID)
			}
		}
		if len(roles) > 0 {
			sess.SetMetadata("role_ids", roles)
		}
	}
	return sess
}

type SSETransport struct {
	mcpServer *server.Server
	sessions  map[uuid.UUID]*server.Session
	channels  map[uuid.UUID]chan *protocol.JSONRPCMessage
	mu        sync.RWMutex
}

func NewSSETransport(s *server.Server) *SSETransport {
	return &SSETransport{
		mcpServer: s,
		sessions:  make(map[uuid.UUID]*server.Session),
		channels:  make(map[uuid.UUID]chan *protocol.JSONRPCMessage),
	}
}

func (t *SSETransport) RegisterRoutes(r chi.Router) {
	r.Get("/sse", t.HandleSSE)
	r.Post("/message", t.HandleMessage)
	r.Post("/rpc", t.HandleRPC)
}

func (t *SSETransport) HandleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	orgID, userID, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "MCP requires an authenticated caller", nil)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	sess := internalSession(r, orgID, userID)
	msgChan := make(chan *protocol.JSONRPCMessage, 50)

	t.mu.Lock()
	t.sessions[sess.ID] = sess
	t.channels[sess.ID] = msgChan
	t.mu.Unlock()

	defer func() {
		t.mu.Lock()
		delete(t.sessions, sess.ID)
		delete(t.channels, sess.ID)
		t.mu.Unlock()
		close(msgChan)
	}()

	// Send initial session identification event
	fmt.Fprintf(w, "event: endpoint\ndata: /api/v1/mcp/message?session_id=%s\n\n", sess.ID.String())
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			// Ping to keep connection alive
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case msg := <-msgChan:
			bytes, err := json.Marshal(msg)
			if err == nil {
				fmt.Fprintf(w, "data: %s\n\n", string(bytes))
				flusher.Flush()
			}
		}
	}
}

func (t *SSETransport) HandleMessage(w http.ResponseWriter, r *http.Request) {
	sessStr := r.URL.Query().Get("session_id")
	sessID, err := uuid.Parse(sessStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid session_id query", nil)
		return
	}

	t.mu.RLock()
	sess, exists := t.sessions[sessID]
	msgChan, chanExists := t.channels[sessID]
	t.mu.RUnlock()

	if !exists || !chanExists {
		response.Error(w, http.StatusNotFound, "SESSION_NOT_FOUND", "session not found or expired", nil)
		return
	}

	var msg protocol.JSONRPCMessage
	if errDec := json.NewDecoder(r.Body).Decode(&msg); errDec != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", errDec.Error(), nil)
		return
	}

	sessionCtx := server.ContextWithSession(postgres.WithOrgID(r.Context(), sess.OrganizationID), sess)
	resp := t.mcpServer.HandleMessage(sessionCtx, &msg)

	if resp != nil {
		select {
		case msgChan <- resp:
		default:
			// Channel buffer full
		}
	}

	response.JSON(w, http.StatusOK, map[string]bool{"success": true}, nil)
}

// HandleRPC serves one JSON-RPC message for a signed-in user (session JWT),
// e.g. the web app or the CLI's legacy proxy. It reaches only the real tools.
func (t *SSETransport) HandleRPC(w http.ResponseWriter, r *http.Request) {
	var msg protocol.JSONRPCMessage
	if errDec := json.NewDecoder(r.Body).Decode(&msg); errDec != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", errDec.Error(), nil)
		return
	}

	orgID, userID, ok := identity(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "MCP requires an authenticated caller", nil)
		return
	}
	sess := internalSession(r, orgID, userID)
	sessionCtx := server.ContextWithSession(postgres.WithOrgID(r.Context(), orgID), sess)

	resp := t.mcpServer.HandleMessage(sessionCtx, &msg)
	if resp != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	} else {
		// A notification: accepted, nothing to answer.
		w.WriteHeader(http.StatusAccepted)
	}
}
