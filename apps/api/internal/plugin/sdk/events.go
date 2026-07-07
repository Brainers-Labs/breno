package sdk

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type PluginEvent struct {
	ID        uuid.UUID              `json:"id"`
	Type      string                 `json:"type"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp time.Time              `json:"timestamp"`
}

func PublishEvent(ctx context.Context, eventType string, payload map[string]interface{}) *PluginEvent {
	return &PluginEvent{
		ID:        uuid.New(),
		Type:      eventType,
		Payload:   payload,
		Timestamp: time.Now(),
	}
}
