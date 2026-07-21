package application

import (
	"sync"
	"testing"
	"time"
)

func TestEventBus_PublishDeliversToSubscriber(t *testing.T) {
	b := NewEventBus()
	received := make(chan Event, 1)
	b.Subscribe(EventSyncCompleted, func(e Event) { received <- e })

	b.Publish(Event{Type: EventSyncCompleted, ConnectorID: "c1"})

	select {
	case e := <-received:
		if e.ConnectorID != "c1" {
			t.Errorf("ConnectorID = %q, want c1", e.ConnectorID)
		}
	case <-time.After(time.Second):
		t.Fatal("handler was not called within timeout")
	}
}

func TestEventBus_PublishDeliversToAllSubscribers(t *testing.T) {
	b := NewEventBus()
	var wg sync.WaitGroup
	wg.Add(3)
	for i := 0; i < 3; i++ {
		b.Subscribe(EventConnectorStarted, func(Event) { wg.Done() })
	}

	b.Publish(Event{Type: EventConnectorStarted})

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("not all subscribers were called within timeout")
	}
}

func TestEventBus_PublishWithNoSubscribersDoesNotPanic(t *testing.T) {
	b := NewEventBus()
	b.Publish(Event{Type: EventRateLimitHit}) // must simply be a no-op
}

func TestEventBus_SubscribersOnlyReceiveTheirOwnEventType(t *testing.T) {
	b := NewEventBus()
	gotStarted := make(chan struct{}, 1)
	gotFailed := make(chan struct{}, 1)
	b.Subscribe(EventConnectorStarted, func(Event) { gotStarted <- struct{}{} })
	b.Subscribe(EventConnectorFailed, func(Event) { gotFailed <- struct{}{} })

	b.Publish(Event{Type: EventConnectorStarted})

	select {
	case <-gotStarted:
	case <-time.After(time.Second):
		t.Fatal("expected the ConnectorStarted subscriber to fire")
	}
	select {
	case <-gotFailed:
		t.Error("the ConnectorFailed subscriber must not have fired")
	case <-time.After(50 * time.Millisecond):
		// expected: nothing arrived
	}
}
