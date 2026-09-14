package attention

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"company-brain/api/internal/events"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

// WorkspaceResolver resolves workspace by ID.
type WorkspaceResolver interface {
	Get(ctx context.Context, id uuid.UUID) (*workspace.Workspace, error)
}

// EventSubscriber subscribes to events.
type EventSubscriber interface {
	Subscribe(eventType events.EventType, handler events.EventHandler)
}

// AttentionEventSubscriber listens to ingested documents and connector syncs
// to evaluate suggestions (Level 1) or prepare/suspend approvals (Level 2/3).
type AttentionEventSubscriber struct {
	engine   *Engine
	bus      EventSubscriber
	wsReader WorkspaceResolver
	log      *slog.Logger
}

// NewSubscriber creates an attention event subscriber.
func NewSubscriber(engine *Engine, bus EventSubscriber, wsReader WorkspaceResolver, log *slog.Logger) *AttentionEventSubscriber {
	if log == nil {
		log = slog.Default()
	}
	return &AttentionEventSubscriber{
		engine:   engine,
		bus:      bus,
		wsReader: wsReader,
		log:      log,
	}
}

// Start registers handlers on the event bus for proactive attention scoring.
func (s *AttentionEventSubscriber) Start(ctx context.Context) {
	if s.bus == nil {
		return
	}
	s.bus.Subscribe(events.DocumentUploaded, s.handleEvent)
	s.bus.Subscribe(events.DocumentIngested, s.handleEvent)
	s.bus.Subscribe(events.ConnectorSyncCompleted, s.handleEvent)
	s.log.Info("attention event subscriber started for proactive suggestions")
}

func (s *AttentionEventSubscriber) handleEvent(ctx context.Context, ev *events.CloudEvent) error {
	if ev == nil || ev.OrgID == uuid.Nil {
		return nil
	}

	var actorID uuid.UUID
	if ev.Actor != "" {
		if id, err := uuid.Parse(ev.Actor); err == nil {
			actorID = id
		}
	}
	// Fallback to correlation or metadata actor if available
	if actorID == uuid.Nil {
		if mActor, ok := ev.Metadata["actor_id"].(string); ok {
			if id, err := uuid.Parse(mActor); err == nil {
				actorID = id
			}
		}
	}
	if actorID == uuid.Nil {
		// Cannot route personal attention without an actor
		return nil
	}

	ws, err := s.wsReader.Get(ctx, ev.OrgID)
	if err != nil || ws == nil {
		s.log.Debug("workspace not found for proactive attention event", slog.String("org_id", ev.OrgID.String()))
		return nil
	}

	content := ev.Subject
	if dataBytes, err := json.Marshal(ev.Data); err == nil && len(dataBytes) > 2 {
		content = fmt.Sprintf("%s\n%s", ev.Subject, string(dataBytes))
	}
	if content == "" {
		content = string(ev.Type)
	}

	title := ev.Subject
	if title == "" {
		title = string(ev.Type)
	}

	captured := CapturedEvent{
		ID:          uuid.New(),
		WorkspaceID: ws.ID,
		ActorID:     actorID,
		Content:     content,
		Title:       title,
		Source:      ev.Source,
	}

	res, err := s.engine.Evaluate(ctx, *ws, actorID, captured)
	if err != nil {
		s.log.Warn("proactive attention evaluation failed", slog.String("event_type", string(ev.Type)), slog.Any("error", err))
		return nil
	}

	s.log.Info("proactive attention event scored",
		slog.String("event_type", string(ev.Type)),
		slog.Int("level", int(res.Decision.Level)),
		slog.String("routed", res.Routed),
		slog.Float64("score", res.Score.OverallScore),
	)
	return nil
}
