package commitment

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func TestStoreCommitment_PersonalIsolation(t *testing.T) {
	personalWS := uuid.New()
	orgWS := uuid.New()
	actor := uuid.New()
	eng := newFakeEngine()

	envPersonal := domain.Envelope{WorkspaceID: personalWS, OwnerID: &actor, Sensitivity: "internal", Scope: "personal", Permissions: json.RawMessage(`{}`)}
	text := "I'll send you the proposal tomorrow"
	now := time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC)
	due := ParseDue(text, now)

	id, err := StoreCommitment(context.Background(), eng, envPersonal, text, due, domain.Provenance{ConnectorID: "test"})
	if err != nil {
		t.Fatalf("store err: %v", err)
	}
	if id == "" {
		t.Fatal("id empty")
	}

	// Verify stored record isolation
	records, err := eng.Recall(context.Background(), personalWS, domain.LayerLongTerm, Prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 personal record got %d", len(records))
	}
	if records[0].WorkspaceIDOrOrg() != personalWS {
		t.Fatal("workspace mismatch")
	}
	if records[0].Scope != "personal" {
		t.Fatalf("scope expected personal got %q", records[0].Scope)
	}
	if records[0].Key[:len(Prefix)] != Prefix {
		t.Fatalf("key prefix mismatch %q", records[0].Key)
	}

	// Resurface from same workspace returns it
	asOf := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	dueList, err := ListDueCommitments(context.Background(), eng, personalWS, actor, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if len(dueList) != 1 {
		t.Fatalf("expected 1 due got %d", len(dueList))
	}

	// Wrong workspace returns 0 — hard rule personal vs org isolation
	otherActor := uuid.New()
	dueList2, err := ListDueCommitments(context.Background(), eng, orgWS, otherActor, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if len(dueList2) != 0 {
		t.Fatalf("cross-workspace leak: expected 0 got %d", len(dueList2))
	}
}

func TestStoreCommitment_MissingWorkspace(t *testing.T) {
	eng := newFakeEngine()
	env := domain.Envelope{WorkspaceID: uuid.Nil, Sensitivity: "internal", Scope: "organization"}
	_, err := StoreCommitment(context.Background(), eng, env, "I'll send tomorrow", DueFrame{}, domain.Provenance{})
	if err == nil {
		t.Fatal("expected error for missing workspace")
	}
}

func TestStoreCommitment_EmptyText(t *testing.T) {
	eng := newFakeEngine()
	ws := uuid.New()
	env := domain.Envelope{WorkspaceID: ws, Sensitivity: "internal", Scope: "organization"}
	_, err := StoreCommitment(context.Background(), eng, env, "", DueFrame{}, domain.Provenance{})
	if err == nil {
		t.Fatal("expected error for empty text")
	}
}
