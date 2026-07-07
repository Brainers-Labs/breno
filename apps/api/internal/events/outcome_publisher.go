package events

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// BusOutcomePublisher adapts the event bus to the agent package's narrow
// OutcomePublisher interface, so the workflow engine can emit learning
// outcomes without importing this package's concrete types.
type BusOutcomePublisher struct {
	bus *AsynchronousEventBus
}

func NewBusOutcomePublisher(bus *AsynchronousEventBus) *BusOutcomePublisher {
	return &BusOutcomePublisher{bus: bus}
}

// PublishOutcome builds a CloudEvent from a workflow outcome and publishes it.
func (p *BusOutcomePublisher) PublishOutcome(ctx context.Context, eventType string, orgID uuid.UUID, payload map[string]interface{}) {
	if p.bus == nil {
		return
	}
	p.bus.Publish(ctx, &CloudEvent{
		SpecVersion: "1.0",
		ID:          uuid.NewString(),
		Source:      "workflow-engine",
		Type:        EventType(eventType),
		Time:        time.Now(),
		OrgID:       orgID,
		Data:        payload,
	})
}
