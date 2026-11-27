package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemoryStore is a concurrency-safe in-memory Store for tests and local
// harness development. It is not the production source of truth: production
// uses the Postgres tables in migration 111.
type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[uuid.UUID]*Session
	events   map[uuid.UUID][]Event
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		sessions: make(map[uuid.UUID]*Session),
		events:   make(map[uuid.UUID][]Event),
	}
}

func (m *MemoryStore) CreateSession(_ context.Context, s *Session) error {
	if err := s.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.sessions[s.ID]; exists {
		return fmt.Errorf("harness: session %s already exists", s.ID)
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	if s.Context == nil {
		s.Context = json.RawMessage(`{}`)
	}
	m.sessions[s.ID] = cloneSession(s)
	return nil
}

func (m *MemoryStore) UpdateSession(_ context.Context, s *Session) error {
	if err := s.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, exists := m.sessions[s.ID]
	if !exists {
		return ErrSessionNotFound
	}
	if current.OrgID != s.OrgID {
		return ErrSessionNotFound
	}
	m.sessions[s.ID] = cloneSession(s)
	return nil
}

func (m *MemoryStore) GetSession(_ context.Context, orgID, sessionID uuid.UUID) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, exists := m.sessions[sessionID]
	if !exists || s.OrgID != orgID {
		return nil, ErrSessionNotFound
	}
	return cloneSession(s), nil
}

func (m *MemoryStore) AppendEvent(_ context.Context, orgID, sessionID uuid.UUID, typ EventType, payload json.RawMessage) (Event, error) {
	if typ == "" {
		return Event{}, fmt.Errorf("harness: event type is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, exists := m.sessions[sessionID]
	if !exists || s.OrgID != orgID {
		return Event{}, ErrSessionNotFound
	}
	if payload == nil {
		payload = json.RawMessage(`{}`)
	}
	next := int64(len(m.events[sessionID])) + 1
	ev := Event{
		SessionID: sessionID,
		Seq:       next,
		Type:      typ,
		Payload:   append(json.RawMessage(nil), payload...),
		At:        time.Now().UTC(),
	}
	m.events[sessionID] = append(m.events[sessionID], ev)
	return ev, nil
}

func (m *MemoryStore) Events(_ context.Context, orgID, sessionID uuid.UUID, afterSeq int64) ([]Event, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, exists := m.sessions[sessionID]
	if !exists || s.OrgID != orgID {
		return nil, ErrSessionNotFound
	}
	all := m.events[sessionID]
	out := make([]Event, 0, len(all))
	for _, ev := range all {
		if ev.Seq <= afterSeq {
			continue
		}
		ev.Payload = append(json.RawMessage(nil), ev.Payload...)
		out = append(out, ev)
	}
	return out, nil
}

func cloneSession(s *Session) *Session {
	cp := *s
	if s.Context != nil {
		cp.Context = append(json.RawMessage(nil), s.Context...)
	}
	return &cp
}
