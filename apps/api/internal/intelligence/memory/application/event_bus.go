package application

import (
	"sync"

	"company-brain/api/internal/intelligence/memory/domain"
)

type EventHandler func(event domain.MemoryDomainEvent)

type EventBus struct {
	mu          sync.RWMutex
	subscribers map[domain.EventType][]EventHandler
}

func NewEventBus() *EventBus {
	return &EventBus{
		subscribers: make(map[domain.EventType][]EventHandler),
	}
}

func (b *EventBus) Subscribe(eventType domain.EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subscribers[eventType] = append(b.subscribers[eventType], handler)
}

func (b *EventBus) Publish(event domain.MemoryDomainEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	handlers, exists := b.subscribers[event.Type]
	if !exists {
		return
	}

	for _, handler := range handlers {
		go handler(event) // async execute
	}
}
