package attention

import (
	"context"
	"fmt"
	"testing"
	"time"

	"company-brain/api/internal/events"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type fakeBus struct {
	handlers map[events.EventType]events.EventHandler
}

func (b *fakeBus) Subscribe(t events.EventType, h events.EventHandler) {
	if b.handlers == nil {
		b.handlers = make(map[events.EventType]events.EventHandler)
	}
	b.handlers[t] = h
}

type fakeWSReader struct {
	ws map[uuid.UUID]workspace.Workspace
}

func (r *fakeWSReader) Get(ctx context.Context, id uuid.UUID) (*workspace.Workspace, error) {
	w, ok := r.ws[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return &w, nil
}

type recordingSink struct {
	scheduled []string
}

func (s *recordingSink) Schedule(ctx context.Context, workspaceID, userID uuid.UUID, title, message string) error {
	s.scheduled = append(s.scheduled, title+": "+message)
	return nil
}

func TestAttentionEventSubscriber(t *testing.T) {
	orgID := uuid.New()
	actorID := uuid.New()

	ws := workspace.Workspace{ID: orgID, Type: workspace.TypeOrganization, Name: "Acme"}
	wsReader := &fakeWSReader{ws: map[uuid.UUID]workspace.Workspace{orgID: ws}}
	scorer := NewRuleScorer()
	engine := NewEngine(scorer, nil, nil)
	sink := &recordingSink{}
	engine.SetNotificationSink(sink)

	bus := &fakeBus{}
	subscriber := NewSubscriber(engine, bus, wsReader, nil)
	subscriber.Start(context.Background())

	// Test DocumentIngested event with content triggering suggest or prepare
	handler, ok := bus.handlers[events.DocumentIngested]
	if !ok {
		t.Fatalf("expected DocumentIngested handler to be registered")
	}

	cloudEv := &events.CloudEvent{
		ID:      uuid.New().String(),
		OrgID:   orgID,
		Actor:   actorID.String(),
		Type:    events.DocumentIngested,
		Subject: "Q3 Strategy Proposal",
		Data:    map[string]any{"note": "please review the proposal and send draft feedback"},
		Time:    time.Now(),
	}

	err := handler(context.Background(), cloudEv)
	if err != nil {
		t.Fatalf("handler failed: %v", err)
	}

	// Should have routed and potentially scheduled a notification
	t.Logf("proactive notifications recorded: %d", len(sink.scheduled))
}
