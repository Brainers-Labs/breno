package application

import (
	"sync"
)

// EventType identifies a platform-level connector lifecycle event.
type EventType string

const (
	EventConnectorStarted   EventType = "ConnectorStarted"
	EventConnectorCompleted EventType = "ConnectorCompleted"
	EventConnectorFailed    EventType = "ConnectorFailed"
	EventWebhookReceived    EventType = "WebhookReceived"
	EventSyncCompleted      EventType = "SyncCompleted"
	EventCheckpointUpdated  EventType = "CheckpointUpdated"
	EventCredentialExpired  EventType = "CredentialExpired" // #nosec G101 -- event name, not a credential
	EventRateLimitHit       EventType = "RateLimitHit"
)

// Event is the envelope for all connector lifecycle events.
type Event struct {
	Type        EventType              `json:"type"`
	ConnectorID string                 `json:"connector_id"`
	OrgID       string                 `json:"org_id"`
	Payload     map[string]interface{} `json:"payload"`
}

// EventHandler is a callback invoked when a subscribed event fires.
type EventHandler func(event Event)

// EventBus is an in-process, synchronous pub-sub bus for connector lifecycle events.
// Future: can be swapped for a message broker (Redis Streams, NATS, Kafka) without changing callers.
type EventBus struct {
	mu          sync.RWMutex
	subscribers map[EventType][]EventHandler
}

// NewEventBus creates an initialised EventBus.
func NewEventBus() *EventBus {
	return &EventBus{
		subscribers: make(map[EventType][]EventHandler),
	}
}

// Subscribe registers a handler to be called when events of the given type are published.
func (b *EventBus) Subscribe(eventType EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subscribers[eventType] = append(b.subscribers[eventType], handler)
}

// Publish dispatches an event to all registered subscribers synchronously.
// Each handler runs in its own goroutine to avoid blocking the publisher.
func (b *EventBus) Publish(event Event) {
	b.mu.RLock()
	handlers := b.subscribers[event.Type]
	b.mu.RUnlock()

	for _, h := range handlers {
		go h(event) // fire-and-forget; handlers must be non-blocking or use internal queues
	}
}
