package sdk

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestPluginContext_RoundTripsThroughContext(t *testing.T) {
	want := &PluginContext{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		WorkspaceID:    uuid.New(),
		CorrelationID:  "corr-123",
		Permissions:    []string{"memory.read"},
	}
	ctx := WithPluginContext(context.Background(), want)

	got, ok := FromContext(ctx)
	if !ok {
		t.Fatal("expected FromContext to find the plugin context that was set")
	}
	if got != want {
		t.Error("expected FromContext to return the exact same pointer that was stored")
	}
}

func TestPluginContext_FromContext_MissingReportsNotOK(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Error("expected FromContext on a plain context (no plugin context set) to report not-ok")
	}
}

func TestPublishEvent_PopulatesIDTypeAndPayload(t *testing.T) {
	payload := map[string]interface{}{"key": "value"}
	ev := PublishEvent(context.Background(), "document.created", payload)

	if ev.ID == uuid.Nil {
		t.Error("expected a non-nil generated event ID")
	}
	if ev.Type != "document.created" {
		t.Errorf("Type = %q, want %q", ev.Type, "document.created")
	}
	if ev.Payload["key"] != "value" {
		t.Errorf("expected the payload to be carried through unchanged, got %v", ev.Payload)
	}
	if ev.Timestamp.IsZero() {
		t.Error("expected a non-zero Timestamp")
	}
}

func TestPublishEvent_EachCallGetsAUniqueID(t *testing.T) {
	a := PublishEvent(context.Background(), "x", nil)
	b := PublishEvent(context.Background(), "x", nil)
	if a.ID == b.ID {
		t.Error("expected two separate PublishEvent calls to get distinct IDs")
	}
}
