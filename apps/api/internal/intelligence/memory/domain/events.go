package domain

import (
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	EventMemoryCreated          EventType = "MemoryCreated"
	EventMemoryUpdated          EventType = "MemoryUpdated"
	EventMemoryForgotten        EventType = "MemoryForgotten"
	EventMemoryValidated        EventType = "MemoryValidated"
	EventMemoryContested        EventType = "MemoryContested"
	EventMemoryRecalled         EventType = "MemoryRecalled"
	EventDecisionRecorded       EventType = "DecisionRecorded"
	EventConversationSummarized EventType = "ConversationSummarized"
)

type MemoryDomainEvent struct {
	ID        uuid.UUID   `json:"id"`
	OrgID     uuid.UUID   `json:"org_id"`
	Type      EventType   `json:"type"`
	Payload   interface{} `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
}
