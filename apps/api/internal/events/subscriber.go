package events

import (
	"context"
	"log/slog"

	memoryApp "company-brain/api/internal/intelligence/memory/application"
)

type MemoryEventSubscriber struct {
	engine *memoryApp.MemoryEngine
	bus    *AsynchronousEventBus
	log    *slog.Logger
}

func NewMemoryEventSubscriber(engine *memoryApp.MemoryEngine, bus *AsynchronousEventBus, log *slog.Logger) *MemoryEventSubscriber {
	if log == nil {
		log = slog.Default()
	}
	return &MemoryEventSubscriber{
		engine: engine,
		bus:    bus,
		log:    log,
	}
}

func (s *MemoryEventSubscriber) Start(ctx context.Context) {
	s.bus.Subscribe(DecisionApproved, s.handleDecisionApproved)
	s.bus.Subscribe(WorkflowCompleted, s.handleWorkflowCompleted)
	s.bus.Subscribe(MemoryReinforced, s.handleMemoryReinforced)
	s.bus.Subscribe(WorkflowFailed, s.handleWorkflowFailed)
}

func (s *MemoryEventSubscriber) handleDecisionApproved(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("MemoryEventSubscriber: received DecisionApproved event, reinforcing memory", slog.String("event_id", ev.ID))
	return nil
}

func (s *MemoryEventSubscriber) handleWorkflowCompleted(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("MemoryEventSubscriber: received WorkflowCompleted event, learning from outcome", slog.String("event_id", ev.ID))
	return nil
}

func (s *MemoryEventSubscriber) handleMemoryReinforced(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("MemoryEventSubscriber: received MemoryReinforced event", slog.String("event_id", ev.ID))
	return nil
}

func (s *MemoryEventSubscriber) handleWorkflowFailed(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("MemoryEventSubscriber: received WorkflowFailed event, auditing failure cause", slog.String("event_id", ev.ID))
	return nil
}
