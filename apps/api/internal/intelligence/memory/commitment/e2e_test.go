package commitment

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func TestE2E_CaptureStoreResurfaceWithArtifact(t *testing.T) {
	personalWS := uuid.New()
	actor := uuid.New()
	eng := newFakeEngine()
	env := domain.Envelope{WorkspaceID: personalWS, OwnerID: &actor, Sensitivity: "internal", Scope: "personal", Permissions: json.RawMessage(`{}`)}

	// Step 1: captured content
	content := "I'll send you the proposal tomorrow"
	now := time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC)

	// Step 2: Detect
	ok, due := DetectCommitment(content)
	if !ok {
		t.Fatal("should detect commitment")
	}
	// Due should be tomorrow
	expectedDue := ParseDue(content, now)
	if expectedDue.Due == nil {
		t.Fatal("expected due tomorrow")
	}
	// Use parsed due
	due.SourceEventID = "evt-123"
	if due.Due == nil {
		due = expectedDue
		due.SourceEventID = "evt-123"
	}

	// Step 3: Store via ObserveWithEnvelope
	prov := domain.Provenance{ConnectorID: "gmail", DocumentID: "doc-proposal-123"}
	storedID, err := StoreCommitment(context.Background(), eng, env, content, due, prov)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if storedID == "" {
		t.Fatal("empty id")
	}

	// Step 4: Resurface on schedule with artifact
	tomorrow := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	finder := &fakeArtifactFinder{keyword: "proposal", docID: "doc-proposal-123"}

	// ListDue returns MemoryRecord
	list, err := ListDueWithHorizon(context.Background(), eng, personalWS, actor, tomorrow, 24*time.Hour, finder)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 due commitment, got %d", len(list))
	}
	if list[0].Key != Prefix+storedID {
		t.Fatalf("key mismatch %q vs %q", list[0].Key, Prefix+storedID)
	}

	// Enriched resurface with artifact
	enriched, err := ResurfaceWithArtifact(context.Background(), eng, personalWS, actor, tomorrow, 24*time.Hour, finder)
	if err != nil {
		t.Fatal(err)
	}
	if len(enriched) != 1 {
		t.Fatalf("enriched len 1 expected got %d", len(enriched))
	}
	if enriched[0].ArtifactID == nil || *enriched[0].ArtifactID != "doc-proposal-123" {
		t.Fatalf("artifact not attached %+v", enriched[0])
	}
	if enriched[0].Status != StatusPending {
		t.Fatalf("status should remain pending, got %q", enriched[0].Status)
	}

	// Negative: personal commitment never resurfaces in org query
	orgWS := uuid.New()
	orgList, err := ListDueCommitments(context.Background(), eng, orgWS, uuid.New(), tomorrow)
	if err != nil {
		t.Fatal(err)
	}
	if len(orgList) != 0 {
		t.Fatalf("org should see 0 personal commitments, got %d", len(orgList))
	}

	// Negative: before due horizon, not listed
	yesterday := time.Date(2026, 9, 10, 10, 0, 0, 0, time.UTC)
	early, _ := ListDueCommitments(context.Background(), eng, personalWS, actor, yesterday)
	if len(early) != 0 {
		t.Fatalf("early asOf should see 0, got %d", len(early))
	}

	// Ladder check: commitment detection routes at most suggest (1) not prepare
	level := LadderForCommitment(ok)
	if level != LadderSuggest {
		t.Fatalf("ladder level should be suggest got %d", level)
	}
	if level > LadderSuggest {
		t.Fatal("ladder must not exceed suggest for commitment")
	}
}
