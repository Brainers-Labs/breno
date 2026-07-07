package events

import (
	"context"
	"encoding/json"
	"log/slog"

	memoryDom "company-brain/api/internal/intelligence/memory/domain"

	memoryApp "company-brain/api/internal/intelligence/memory/application"
	"github.com/google/uuid"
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

// outcomePayload is the subset of an outcome event's data the learning loop
// consumes. Producers put these fields in CloudEvent.Data.
type outcomePayload struct {
	AgentName  string `json:"agent_name"`
	Goal       string `json:"goal"`
	DurationMS int    `json:"duration_ms"`
	Retries    int    `json:"retries"`
	Error      string `json:"error"`
}

func (s *MemoryEventSubscriber) parse(ev *CloudEvent) outcomePayload {
	var p outcomePayload
	if raw, err := json.Marshal(ev.Data); err == nil {
		_ = json.Unmarshal(raw, &p)
	}
	return p
}

// recordOutcome is the load-bearing learning action: it writes an execution
// memory for an outcome, so agent performance accumulates and DiscoverPatterns
// can learn from real history. This is what closes the loop the audit found
// severed (H3.1) — the handlers below are no longer no-ops.
func (s *MemoryEventSubscriber) recordOutcome(ctx context.Context, ev *CloudEvent, status string) error {
	if s.engine == nil {
		return nil
	}
	p := s.parse(ev)
	rec := &memoryDom.ExecutionMemory{
		ID:         uuid.New(),
		OrgID:      ev.OrgID,
		AgentName:  p.AgentName,
		Goal:       p.Goal,
		Status:     status,
		DurationMS: p.DurationMS,
		Retries:    p.Retries,
	}
	if p.Error != "" {
		rec.Failures = []string{p.Error}
	}
	if err := s.engine.RecordExecution(ctx, rec); err != nil {
		return err
	}
	// Surface newly-learnable structure from the accumulated history. Best
	// effort — a discovery failure must not fail event processing.
	_, _ = s.engine.DiscoverPatterns(ctx, ev.OrgID)
	return nil
}

func (s *MemoryEventSubscriber) handleDecisionApproved(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("learning: DecisionApproved -> recording positive outcome", slog.String("event_id", ev.ID))
	return s.recordOutcome(ctx, ev, "approved")
}

func (s *MemoryEventSubscriber) handleWorkflowCompleted(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("learning: WorkflowCompleted -> recording success outcome", slog.String("event_id", ev.ID))
	return s.recordOutcome(ctx, ev, "succeeded")
}

func (s *MemoryEventSubscriber) handleWorkflowFailed(ctx context.Context, ev *CloudEvent) error {
	s.log.Info("learning: WorkflowFailed -> recording failure outcome", slog.String("event_id", ev.ID))
	return s.recordOutcome(ctx, ev, "failed")
}

func (s *MemoryEventSubscriber) handleMemoryReinforced(ctx context.Context, ev *CloudEvent) error {
	// A reinforcement signal is a good moment to consolidate the org's memory
	// so promotions/prunes reflect the new evidence.
	s.log.Info("learning: MemoryReinforced -> consolidating", slog.String("event_id", ev.ID))
	if s.engine == nil {
		return nil
	}
	_, err := s.engine.Consolidate(ctx, ev.OrgID)
	return err
}
