package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"company-brain/api/internal/observability/metrics"
)

type EventHandler func(ctx context.Context, event *CloudEvent) error

type Subscription struct {
	FilterType EventType
	Handler    EventHandler
	MaxRetries int
}

type AsynchronousEventBus struct {
	db         *pgxpool.Pool
	log        *slog.Logger
	subs       map[EventType][]Subscription
	mu         sync.RWMutex
	domainChan chan *CloudEvent
	systemChan chan *CloudEvent
	integrChan chan *CloudEvent
	uiChan     chan *CloudEvent
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewAsynchronousEventBus(db *pgxpool.Pool, log *slog.Logger) *AsynchronousEventBus {
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &AsynchronousEventBus{
		db:         db,
		log:        log,
		subs:       make(map[EventType][]Subscription),
		domainChan: make(chan *CloudEvent, 1000),
		systemChan: make(chan *CloudEvent, 1000),
		integrChan: make(chan *CloudEvent, 1000),
		uiChan:     make(chan *CloudEvent, 1000),
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (b *AsynchronousEventBus) Subscribe(filter EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[filter] = append(b.subs[filter], Subscription{
		FilterType: filter,
		Handler:    handler,
		MaxRetries: 3,
	})
}

func (b *AsynchronousEventBus) Publish(ctx context.Context, event *CloudEvent) {
	// Safely classify into priority buses based on event taxonomy families
	var prefix string
	if len(string(event.Type)) > 5 {
		prefix = string(event.Type)[:5]
	}

	switch prefix {
	case "Syste":
		b.systemChan <- event
	case "Conne":
		b.integrChan <- event
	case "UI.Ac":
		b.uiChan <- event
	default:
		b.domainChan <- event
	}
}

func (b *AsynchronousEventBus) Start() {
	b.wg.Add(4)
	go b.workerLoop(b.systemChan, "SystemBus")
	go b.workerLoop(b.domainChan, "DomainBus")
	go b.workerLoop(b.integrChan, "IntegrationBus")
	go b.workerLoop(b.uiChan, "UIBus")
	go b.reportQueueDepths()
}

// reportQueueDepths exports buffered channel depth so saturation of the
// in-process bus is visible before events start blocking publishers.
func (b *AsynchronousEventBus) reportQueueDepths() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-ticker.C:
			metrics.SetEventQueueDepth("system", len(b.systemChan))
			metrics.SetEventQueueDepth("domain", len(b.domainChan))
			metrics.SetEventQueueDepth("integration", len(b.integrChan))
			metrics.SetEventQueueDepth("ui", len(b.uiChan))
		}
	}
}

func (b *AsynchronousEventBus) Stop() {
	b.cancel()
	b.wg.Wait()
}

func (b *AsynchronousEventBus) workerLoop(ch chan *CloudEvent, busName string) {
	defer b.wg.Done()
	b.log.Info(fmt.Sprintf("Starting Event Bus worker: %s", busName))
	for {
		select {
		case <-b.ctx.Done():
			return
		case event := <-ch:
			b.dispatch(event)
		}
	}
}

func (b *AsynchronousEventBus) dispatch(event *CloudEvent) {
	b.mu.RLock()
	handlers, found := b.subs[event.Type]
	b.mu.RUnlock()

	if !found {
		return
	}

	for _, sub := range handlers {
		go b.executeWithRetry(sub, event)
	}
}

// DeliverSync runs every subscriber for the event synchronously and returns
// the first handler error. The outbox dispatcher uses this so it only marks a
// row dispatched once delivery actually succeeded (at-least-once). It does NOT
// write to the DLQ on failure — that is the dispatcher's decision, and only
// once the retry budget is exhausted. Writing here would DLQ the event on every
// transient retry, flooding the DLQ and defeating the retry budget.
func (b *AsynchronousEventBus) DeliverSync(ctx context.Context, event *CloudEvent) error {
	b.mu.RLock()
	handlers := append([]Subscription(nil), b.subs[event.Type]...)
	b.mu.RUnlock()

	var firstErr error
	for _, sub := range handlers {
		if err := sub.Handler(ctx, event); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (b *AsynchronousEventBus) executeWithRetry(sub Subscription, event *CloudEvent) {
	var err error
	for attempt := 1; attempt <= sub.MaxRetries; attempt++ {
		err = sub.Handler(b.ctx, event)
		if err == nil {
			return
		}

		b.log.Warn("Event handler failed, retrying...",
			"event_id", event.ID,
			"attempt", attempt,
			"error", err,
		)

		// Exponential Backoff with Jitter
		backoff := time.Duration(attempt*attempt) * 100 * time.Millisecond
		jitter := time.Duration(rand.Intn(50)) * time.Millisecond // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
		time.Sleep(backoff + jitter)
	}

	b.log.Error("Event processing failed, forwarding to DLQ",
		"event_id", event.ID,
		"error", err,
	)
	b.forwardToDLQ(event, err)
}

func (b *AsynchronousEventBus) forwardToDLQ(event *CloudEvent, err error) {
	if b.db == nil {
		return
	}
	payloadBytes, _ := json.Marshal(event.Data)
	_, dbErr := b.db.Exec(context.Background(), `
		INSERT INTO event_dlq (org_id, event_id, event_type, payload, error_message)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (event_id) DO NOTHING`,
		event.OrgID, uuid.MustParse(event.ID), event.Type, payloadBytes, err.Error(),
	)
	if dbErr != nil {
		b.log.Error("Failed to write to Event DLQ", "error", dbErr)
	}
}

func (b *AsynchronousEventBus) GetMetricsDB() *pgxpool.Pool {
	return b.db
}
