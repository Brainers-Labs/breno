package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/interfaces/mcp/protocol"
	"company-brain/api/internal/interfaces/mcp/server"
)

// tokenVerifier resolves an external bearer token to its org/user/scopes
// (*platform.MCPTokenService — the same tokens the OAuth flow mints).
type tokenVerifier interface {
	VerifyToken(ctx context.Context, raw string) (*platform.MCPTokenIdentity, error)
}

// Header names of the Streamable HTTP transport.
const (
	HeaderSessionID       = "Mcp-Session-Id"
	HeaderProtocolVersion = "MCP-Protocol-Version"
)

// maxBodyBytes bounds one POST (a capture_note of 200k characters fits).
const maxBodyBytes = 4 << 20

// StreamableOptions configure the transport.
type StreamableOptions struct {
	// Codec mints/verifies Mcp-Session-Id values (shared secret across replicas).
	Codec *SessionCodec
	// Ender records sessions ended with DELETE (Redis across replicas).
	Ender SessionEnder
	// AllowedOrigins are the browser origins allowed to call the endpoint
	// (scheme://host[:port]). Requests without an Origin header (every
	// non-browser client) are unaffected.
	AllowedOrigins []string
	// ResourceMetadataURL is the OAuth protected-resource metadata
	// advertised in WWW-Authenticate on 401s.
	ResourceMetadataURL string
	// KeepAlive is the SSE comment interval while a tool call runs.
	KeepAlive time.Duration
	Log       *slog.Logger
}

// StreamableHTTP is the MCP Streamable HTTP transport (protocol 2025-06-18,
// also negotiating 2025-03-26 and accepting 2024-11-05 clients) that
// external AI clients — Claude, ChatGPT, Cursor, any MCP client — connect
// to. One endpoint:
//
//   - POST: one JSON-RPC message (or a batch, for versions that allow
//     batching). Requests are answered with application/json, or with a
//     text/event-stream when the client accepts it and the call runs a tool
//     (keep-alives hold the connection through proxies during long asks).
//     Notifications/responses alone get 202 Accepted.
//   - GET: 405 — the server sends no unsolicited messages, which the spec
//     allows, and it keeps every replica free of long-lived streams.
//   - DELETE: ends the session named by Mcp-Session-Id.
//
// It authenticates every request with a bearer sirmx_mcp_* token and builds
// a scoped session plus an RLS-scoped context per request, so a token can
// only ever reach the one workspace it was minted for, as its own user.
type StreamableHTTP struct {
	mcpServer *server.Server
	verifier  tokenVerifier
	opts      StreamableOptions
	origins   map[string]bool
}

func NewStreamableHTTP(s *server.Server, v tokenVerifier, opts StreamableOptions) *StreamableHTTP {
	if opts.Codec == nil {
		opts.Codec = NewSessionCodec(nil, 0)
	}
	if opts.Ender == nil {
		opts.Ender = NewMemorySessionEnder()
	}
	if opts.KeepAlive <= 0 {
		opts.KeepAlive = 15 * time.Second
	}
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	t := &StreamableHTTP{mcpServer: s, verifier: v, opts: opts, origins: map[string]bool{}}
	for _, o := range opts.AllowedOrigins {
		if n := normalizeOrigin(o); n != "" {
			t.origins[n] = true
		}
	}
	return t
}

func normalizeOrigin(o string) string {
	u, err := url.Parse(strings.TrimSpace(o))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

// ServeHTTP dispatches by method.
func (t *StreamableHTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// DNS-rebinding protection: a browser page may only call us from an
	// allowed origin. Checked before anything else, including auth.
	if o := r.Header.Get("Origin"); o != "" && !t.origins[normalizeOrigin(o)] {
		writeRPCError(w, http.StatusForbidden, protocol.InvalidRequest, "Origin not allowed")
		return
	}
	switch r.Method {
	case http.MethodPost, http.MethodGet, http.MethodDelete:
	default:
		w.Header().Set("Allow", "POST, GET, DELETE")
		writeRPCError(w, http.StatusMethodNotAllowed, protocol.InvalidRequest, "Method not allowed")
		return
	}
	ident, ok := t.authenticate(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost:
		t.handlePost(w, r, ident)
	case http.MethodGet:
		// No server-initiated stream is offered (spec-compliant 405).
		w.Header().Set("Allow", "POST, DELETE")
		writeRPCError(w, http.StatusMethodNotAllowed, protocol.InvalidRequest, "This server does not offer a server-to-client stream; POST JSON-RPC messages instead")
	case http.MethodDelete:
		t.handleDelete(w, r, ident)
	}
}

// HandlePost / HandleGet / HandleDelete let the transport be mounted per method.
func (t *StreamableHTTP) HandlePost(w http.ResponseWriter, r *http.Request)   { t.ServeHTTP(w, r) }
func (t *StreamableHTTP) HandleGet(w http.ResponseWriter, r *http.Request)    { t.ServeHTTP(w, r) }
func (t *StreamableHTTP) HandleDelete(w http.ResponseWriter, r *http.Request) { t.ServeHTTP(w, r) }

func (t *StreamableHTTP) challenge(w http.ResponseWriter, errCode, desc string) {
	v := "Bearer"
	var parts []string
	if errCode != "" {
		parts = append(parts, fmt.Sprintf(`error=%q`, errCode), fmt.Sprintf(`error_description=%q`, desc))
	}
	if t.opts.ResourceMetadataURL != "" {
		parts = append(parts, fmt.Sprintf(`resource_metadata=%q`, t.opts.ResourceMetadataURL))
	}
	if len(parts) > 0 {
		v += " " + strings.Join(parts, ", ")
	}
	w.Header().Set("WWW-Authenticate", v)
	writeRPCError(w, http.StatusUnauthorized, protocol.InvalidRequest, desc)
}

func (t *StreamableHTTP) authenticate(w http.ResponseWriter, r *http.Request) (*platform.MCPTokenIdentity, bool) {
	h := r.Header.Get("Authorization")
	scheme, raw, ok := strings.Cut(h, " ")
	raw = strings.TrimSpace(raw)
	if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" {
		t.challenge(w, "", "Authorization required: send a Bearer token from Breno → Connect AI, or sign in with OAuth")
		return nil, false
	}
	ident, err := t.verifier.VerifyToken(r.Context(), raw)
	if err != nil || ident == nil {
		t.challenge(w, "invalid_token", "The access token is invalid, expired or revoked")
		return nil, false
	}
	return ident, true
}

func acceptsAll(r *http.Request) (jsonOK, sseOK bool) {
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.TrimSpace(accept) == "" {
		return true, false
	}
	wildcard := strings.Contains(accept, "*/*")
	return wildcard || strings.Contains(accept, "application/json") || strings.Contains(accept, "application/*"),
		strings.Contains(accept, "text/event-stream")
}

// parseBody returns the messages and whether the body was a batch. A batch
// element that is not a valid message yields an error response in place.
func parseBody(body []byte) (msgs []*protocol.JSONRPCMessage, batch bool, invalid []*protocol.JSONRPCMessage, err error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, false, nil, errors.New("empty body")
	}
	if body[0] == '[' {
		var raws []json.RawMessage
		if err := json.Unmarshal(body, &raws); err != nil {
			return nil, true, nil, err
		}
		if len(raws) == 0 {
			return nil, true, nil, errors.New("empty batch")
		}
		for _, raw := range raws {
			var m protocol.JSONRPCMessage
			if err := json.Unmarshal(raw, &m); err != nil || m.JSONRPC != "2.0" {
				invalid = append(invalid, protocol.NewErrorResponse(nil, protocol.InvalidRequest, "Invalid JSON-RPC message", nil))
				continue
			}
			msgs = append(msgs, &m)
		}
		return msgs, true, invalid, nil
	}
	var m protocol.JSONRPCMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, false, nil, err
	}
	if m.JSONRPC != "2.0" {
		return nil, false, []*protocol.JSONRPCMessage{protocol.NewErrorResponse(m.ID, protocol.InvalidRequest, `jsonrpc must be "2.0"`, nil)}, nil
	}
	return []*protocol.JSONRPCMessage{&m}, false, nil, nil
}

func (t *StreamableHTTP) sessionContext(r *http.Request, ident *platform.MCPTokenIdentity, version string) context.Context {
	scopes := ident.Scopes
	if len(scopes) == 0 {
		// A token with no scope reaches nothing (an empty scope list would
		// otherwise read as an unrestricted internal session).
		scopes = []string{"none"}
	}
	sess := server.NewScopedSession(ident.OrgID, ident.UserID, scopes)
	sess.SetMetadata("protocol_version", version)
	// RLS org GUC for every repository read underneath the tools.
	return server.ContextWithSession(postgres.WithOrgID(r.Context(), ident.OrgID), sess)
}

func (t *StreamableHTTP) handlePost(w http.ResponseWriter, r *http.Request, ident *platform.MCPTokenIdentity) {
	jsonOK, sseOK := acceptsAll(r)
	if !jsonOK && !sseOK {
		writeRPCError(w, http.StatusNotAcceptable, protocol.InvalidRequest, "Accept must include application/json and/or text/event-stream")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, protocol.ParseError, "Could not read the request body")
		return
	}
	if len(body) > maxBodyBytes {
		writeRPCError(w, http.StatusRequestEntityTooLarge, protocol.InvalidRequest, "Request body too large")
		return
	}
	msgs, batch, invalid, err := parseBody(body)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, protocol.ParseError, "Parse error: "+err.Error())
		return
	}

	// initialize opens a session: no session id is needed (any sent is
	// ignored) and it must arrive alone.
	if !batch && len(msgs) == 1 && msgs[0].Method == "initialize" {
		t.handleInitialize(w, r, ident, msgs[0])
		return
	}
	for i, m := range msgs {
		if m.Method == "initialize" {
			invalid = append(invalid, protocol.NewErrorResponse(m.ID, protocol.InvalidRequest, "initialize must not be part of a batch", nil))
			msgs = append(msgs[:i:i], msgs[i+1:]...)
			break
		}
	}

	sid := strings.TrimSpace(r.Header.Get(HeaderSessionID))
	if sid == "" {
		writeRPCError(w, http.StatusBadRequest, protocol.InvalidRequest, "Mcp-Session-Id header is required (send initialize first)")
		return
	}
	cl, ok := t.liveSession(r.Context(), sid, ident)
	if !ok {
		writeRPCError(w, http.StatusNotFound, protocol.InvalidRequest, "Session not found or expired — initialize a new session")
		return
	}
	version := cl.Version
	if v := strings.TrimSpace(r.Header.Get(HeaderProtocolVersion)); v != "" {
		if !protocol.IsSupportedVersion(v) {
			writeRPCError(w, http.StatusBadRequest, protocol.InvalidRequest, "Unsupported MCP-Protocol-Version: "+v)
			return
		}
		version = v
	}
	if batch && !protocol.AllowsBatching(version) {
		writeRPCError(w, http.StatusBadRequest, protocol.InvalidRequest, "JSON-RPC batching is not supported in protocol version "+version)
		return
	}

	ctx := t.sessionContext(r, ident, version)
	hasRequest, hasToolCall := len(invalid) > 0, false
	for _, m := range msgs {
		if m.IsRequest() {
			hasRequest = true
			if m.Method == "tools/call" {
				hasToolCall = true
			}
		}
	}
	if !hasRequest {
		for _, m := range msgs {
			t.mcpServer.HandleMessage(ctx, m)
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}

	run := func() []*protocol.JSONRPCMessage {
		out := append([]*protocol.JSONRPCMessage{}, invalid...)
		for _, m := range msgs {
			if resp := t.mcpServer.HandleMessage(ctx, m); resp != nil {
				out = append(out, resp)
			}
		}
		return out
	}

	if sseOK && (hasToolCall || !jsonOK) {
		t.streamResponses(w, r, run)
		return
	}
	resps := run()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if batch {
		_ = json.NewEncoder(w).Encode(resps)
		return
	}
	if len(resps) > 0 {
		_ = json.NewEncoder(w).Encode(resps[0])
	}
}

func (t *StreamableHTTP) handleInitialize(w http.ResponseWriter, r *http.Request, ident *platform.MCPTokenIdentity, msg *protocol.JSONRPCMessage) {
	ctx := t.sessionContext(r, ident, protocol.LatestProtocolVersion)
	resp := t.mcpServer.HandleMessage(ctx, msg)
	if resp == nil { // initialize sent as a notification
		writeRPCError(w, http.StatusBadRequest, protocol.InvalidRequest, "initialize must be a request with an id")
		return
	}
	if resp.Error == nil {
		var res protocol.InitializeResult
		_ = json.Unmarshal(resp.Result, &res)
		sid, _ := t.opts.Codec.Mint(ident.OrgID, ident.UserID, res.ProtocolVersion)
		w.Header().Set(HeaderSessionID, sid)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

// liveSession verifies a session id for this token's user and that it was
// not ended. A Redis outage fails open: the session grants nothing by
// itself (the token is checked on every request).
func (t *StreamableHTTP) liveSession(ctx context.Context, sid string, ident *platform.MCPTokenIdentity) (sessionClaims, bool) {
	cl, err := t.opts.Codec.Verify(sid, ident.OrgID, ident.UserID)
	if err != nil {
		return cl, false
	}
	ended, err := t.opts.Ender.Ended(ctx, cl.SID)
	if err != nil {
		t.opts.Log.Warn("mcp: session end-state unavailable; continuing", "error", err)
		return cl, true
	}
	return cl, !ended
}

func (t *StreamableHTTP) handleDelete(w http.ResponseWriter, r *http.Request, ident *platform.MCPTokenIdentity) {
	sid := strings.TrimSpace(r.Header.Get(HeaderSessionID))
	if sid == "" {
		writeRPCError(w, http.StatusBadRequest, protocol.InvalidRequest, "Mcp-Session-Id header is required")
		return
	}
	cl, ok := t.liveSession(r.Context(), sid, ident)
	if !ok {
		writeRPCError(w, http.StatusNotFound, protocol.InvalidRequest, "Session not found or expired")
		return
	}
	if err := t.opts.Ender.End(r.Context(), cl.SID, t.opts.Codec.remaining(cl)); err != nil {
		t.opts.Log.Error("mcp: could not end session", "error", err)
		writeRPCError(w, http.StatusInternalServerError, protocol.InternalError, "Could not end the session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// streamResponses answers over SSE: keep-alive comments while the work
// runs, then each response as a "message" event, then the stream closes.
func (t *StreamableHTTP) streamResponses(w http.ResponseWriter, r *http.Request, run func() []*protocol.JSONRPCMessage) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

	done := make(chan []*protocol.JSONRPCMessage, 1)
	go func() { done <- run() }()
	tick := time.NewTicker(t.opts.KeepAlive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			_, _ = io.WriteString(w, ": keep-alive\n\n")
			_ = rc.Flush()
		case resps := <-done:
			for _, resp := range resps {
				b, err := json.Marshal(resp)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
			}
			_ = rc.Flush()
			return
		}
	}
}

// writeRPCError writes an HTTP error whose body is a JSON-RPC error with a
// null id, which every MCP client can parse.
func writeRPCError(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(protocol.NewErrorResponse(nil, code, msg, nil))
}
