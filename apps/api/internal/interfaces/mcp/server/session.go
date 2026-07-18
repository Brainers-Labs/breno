package server

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"
)

var errMissingTenant = errors.New("mcp: no authenticated tenant in session context")

type Session struct {
	mu             sync.RWMutex
	ID             uuid.UUID
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	WorkspaceID    uuid.UUID
	Role           string
	// Scopes limit what an EXTERNAL (token-authenticated) session may call.
	// Empty means unrestricted — the internal, JWT-authenticated transports —
	// while a scoped session is allow-listed to the real knowledge tools its
	// token grants (see scopes.go). External clients never see the rest.
	Scopes   []string
	Metadata map[string]interface{}
}

func NewSession(orgID, userID uuid.UUID) *Session {
	return &Session{
		ID:             uuid.New(),
		OrganizationID: orgID,
		UserID:         userID,
		Metadata:       make(map[string]interface{}),
	}
}

// NewScopedSession builds a session for an external token-authenticated caller.
func NewScopedSession(orgID, userID uuid.UUID, scopes []string) *Session {
	s := NewSession(orgID, userID)
	s.Scopes = scopes
	return s
}

func (s *Session) SetMetadata(key string, val interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Metadata[key] = val
}

func (s *Session) GetMetadata(key string) (interface{}, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	val, ok := s.Metadata[key]
	return val, ok
}

type SessionContextKey struct{}

func ContextWithSession(ctx context.Context, s *Session) context.Context {
	return context.WithValue(ctx, SessionContextKey{}, s)
}

func SessionFromContext(ctx context.Context) (*Session, bool) {
	s, ok := ctx.Value(SessionContextKey{}).(*Session)
	return s, ok
}

// OrgFromContext returns the tenant an MCP tool must scope to. Tools call
// this instead of trusting any org id passed in their arguments — a client
// cannot request another tenant's data by spoofing a parameter. Returns an
// error when no authenticated session with a real org is present, so tools
// fail closed by default.
func OrgFromContext(ctx context.Context) (uuid.UUID, error) {
	s, ok := SessionFromContext(ctx)
	if !ok || s.OrganizationID == uuid.Nil {
		return uuid.Nil, errMissingTenant
	}
	return s.OrganizationID, nil
}
