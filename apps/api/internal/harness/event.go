package harness

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// EventType is the stable name of one session event.
type EventType string

const (
	EventSessionStarted    EventType = "session.started"
	EventSessionStatus     EventType = "session.status"
	EventMessage           EventType = "message"
	EventToolStarted       EventType = "tool.started"
	EventToolCompleted     EventType = "tool.completed"
	EventApprovalRequested EventType = "approval.requested"
	EventApprovalDecided   EventType = "approval.decided"
	EventCheckpoint        EventType = "session.checkpoint"
	EventRuntime           EventType = "runtime.event"
	EventCompleted         EventType = "session.completed"
	EventFailed            EventType = "session.failed"
	EventCancelled         EventType = "session.cancelled"
)

// Event is one append-only entry in a session's log. Seq is per session and
// strictly increasing; the store is responsible for assigning it.
type Event struct {
	SessionID uuid.UUID       `json:"session_id"`
	Seq       int64           `json:"seq"`
	Type      EventType       `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	At        time.Time       `json:"at"`
}
