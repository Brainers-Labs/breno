package search

import (
	"context"
	"encoding/json"
	"testing"

	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

type envelopeRecorder struct {
	MemorySource
	env   *memDomain.Envelope
	calls int
}

func (r *envelopeRecorder) ObserveWithEnvelope(_ context.Context, _ uuid.UUID, _ memDomain.MemoryLayer, _ string, _ json.RawMessage, _ memDomain.Provenance, env memDomain.Envelope) error {
	r.calls++
	r.env = &env
	return nil
}

// An answer can quote the asker's private memories, so the stored Q&A must be
// private to the asker — never visible to the rest of the workspace.
func TestObserveInteraction_IsPrivateToAsker(t *testing.T) {
	rec := &envelopeRecorder{}
	o := NewContextOrchestrator(rec, nil, nil)
	asker := uuid.New()

	ctx := memDomain.WithViewer(context.Background(), asker)
	if err := o.ObserveInteraction(ctx, uuid.NewString(), uuid.NewString(), "q", "a quoting a private note", 0.9, nil); err != nil {
		t.Fatal(err)
	}
	if rec.env == nil || rec.env.Scope != memDomain.ScopePrivate || rec.env.OwnerID == nil || *rec.env.OwnerID != asker {
		t.Fatalf("Q&A stored with envelope %+v, want private to the asker", rec.env)
	}
}

func TestObserveInteraction_WithoutAskerStoresNothing(t *testing.T) {
	rec := &envelopeRecorder{}
	o := NewContextOrchestrator(rec, nil, nil)
	if err := o.ObserveInteraction(context.Background(), uuid.NewString(), uuid.NewString(), "q", "a", 0.9, nil); err != nil {
		t.Fatal(err)
	}
	if rec.calls != 0 {
		t.Fatal("stored a Q&A with no identified asker")
	}
}
