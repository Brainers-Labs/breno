package bootstrap

import (
	"context"
	"log/slog"

	"company-brain/api/internal/events"
	dochttp "company-brain/api/internal/interfaces/http"
)

func startEventSystem(container *Container, log *slog.Logger) (*events.AsynchronousEventBus, *dochttp.EventHandler, context.CancelFunc) {
// G8 Initialize Event-Driven Enterprise Nervous System
eventBus := events.NewAsynchronousEventBus(container.PG.Pool, log)
eventStore := events.NewEventSourcedStore(container.PG.Pool)
eventHandler := dochttp.NewEventHandler(eventBus, eventStore, container.PG.Pool)
eventBus.Start()
defer eventBus.Stop()

// Transactional outbox dispatcher (H2.1): drains durably-committed events
// to the bus. Leader-elected via advisory lock, so it is safe to run on
// every replica — only one dispatches at a time.
outboxDispatcher := events.NewOutboxDispatcher(container.PG.Pool, eventBus, log)
outboxCtx, cancelOutbox := context.WithCancel(context.Background())
go outboxDispatcher.Run(outboxCtx)
defer cancelOutbox()
	return eventBus, eventHandler, cancelOutbox
}
