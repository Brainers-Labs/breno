package harness

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// Store is the durable session record. The Postgres implementation lives
// alongside this package; MemoryStore is the test/dev implementation.
type Store interface {
	CreateSession(ctx context.Context, s *Session) error
	UpdateSession(ctx context.Context, s *Session) error
	GetSession(ctx context.Context, orgID, sessionID uuid.UUID) (*Session, error)
	// AppendEvent assigns the next sequence and persists the event.
	AppendEvent(ctx context.Context, orgID, sessionID uuid.UUID, typ EventType, payload json.RawMessage) (Event, error)
	// Events returns events with Seq > afterSeq, in order.
	Events(ctx context.Context, orgID, sessionID uuid.UUID, afterSeq int64) ([]Event, error)
}
