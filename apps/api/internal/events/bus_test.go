package events

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEventBus_PublishSubscribe(t *testing.T) {
	bus := NewAsynchronousEventBus(nil, nil)
	bus.Start()
	defer bus.Stop()

	var wg sync.WaitGroup
	wg.Add(1)

	var received *CloudEvent
	bus.Subscribe(UserActive, func(ctx context.Context, event *CloudEvent) error {
		received = event
		wg.Done()
		return nil
	})

	event := &CloudEvent{
		SpecVersion: "1.0",
		ID:          "ce-123",
		Source:      "test-source",
		Type:        UserActive,
		Time:        time.Now(),
		Data:        map[string]string{"user_id": "muhammad"},
		OrgID:       uuid.New(),
	}

	bus.Publish(context.Background(), event)

	wg.Wait()

	if received == nil {
		t.Fatal("expected event to be received by subscriber")
	}
	if received.ID != "ce-123" {
		t.Errorf("unexpected event ID: %s", received.ID)
	}
}

func TestEventBus_RetryExhaustionDLQ(t *testing.T) {
	bus := NewAsynchronousEventBus(nil, nil)
	bus.Start()
	defer bus.Stop()

	var failCount atomic.Int64
	bus.Subscribe(SystemError, func(ctx context.Context, event *CloudEvent) error {
		failCount.Add(1)
		return fmt.Errorf("persistent failure")
	})

	event := &CloudEvent{
		SpecVersion: "1.0",
		ID:          uuid.New().String(),
		Source:      "test-source",
		Type:        SystemError,
		Time:        time.Now(),
		Data:        "critical failure",
		OrgID:       uuid.New(),
	}

	bus.Publish(context.Background(), event)

	// Wait for retries
	time.Sleep(1 * time.Second)

	if got := failCount.Load(); got != 3 {
		t.Errorf("expected 3 retries before forwarding to DLQ, got %d", got)
	}
}
