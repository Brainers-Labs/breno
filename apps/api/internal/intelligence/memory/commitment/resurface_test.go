package commitment

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func TestResurface_DueHorizon(t *testing.T) {
	ws := uuid.New()
	actor := uuid.New()
	eng := newFakeEngine()
	env := domain.Envelope{WorkspaceID: ws, Sensitivity: "internal", Scope: "personal", Permissions: json.RawMessage(`{}`)}

	tomorrow := time.Date(2026, 9, 12, 10, 0, 0, 0, time.UTC)
	dueFrame := DueFrame{Due: &tomorrow, Context: "tomorrow"}

	if _, err := StoreCommitment(context.Background(), eng, env, "I'll send you the proposal tomorrow", dueFrame, domain.Provenance{}); err != nil {
		t.Fatal(err)
	}

	// asOf = tomorrow, horizon 24h => due <= asOf+24h true => listed
	asOfTomorrow := tomorrow
	list, err := ListDueCommitments(context.Background(), eng, ws, actor, asOfTomorrow)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 when asOf=tomorrow got %d", len(list))
	}

	// asOf = yesterday (11th minus 1 day = 10th) => due is 48h ahead, beyond 24h horizon => not listed
	yesterday := time.Date(2026, 9, 10, 10, 0, 0, 0, time.UTC)
	list2, err := ListDueCommitments(context.Background(), eng, ws, actor, yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if len(list2) != 0 {
		t.Fatalf("expected 0 when asOf=yesterday got %d", len(list2))
	}
}

func TestResurface_HorizonCustom(t *testing.T) {
	ws := uuid.New()
	actor := uuid.New()
	eng := newFakeEngine()
	env := domain.Envelope{WorkspaceID: ws, Sensitivity: "internal", Scope: "organization"}

	due := time.Date(2026, 9, 14, 9, 0, 0, 0, time.UTC)
	df := DueFrame{Due: &due, Context: "by friday"}
	if _, err := StoreCommitment(context.Background(), eng, env, "I promise to review by Friday", df, domain.Provenance{}); err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC)
	// 24h horizon: due 3 days away => not listed
	list, _ := ListDueWithHorizon(context.Background(), eng, ws, actor, asOf, 24*time.Hour, nil)
	if len(list) != 0 {
		t.Fatalf("24h horizon should exclude far due, got %d", len(list))
	}
	// 96h horizon: should include
	list2, _ := ListDueWithHorizon(context.Background(), eng, ws, actor, asOf, 96*time.Hour, nil)
	if len(list2) != 1 {
		t.Fatalf("96h horizon should include, got %d", len(list2))
	}
}

func TestIsDue_NilAndExpired(t *testing.T) {
	asOf := time.Now()
	if IsDue(nil, asOf, 24*time.Hour) {
		t.Fatal("nil due should be false")
	}
	past := asOf.Add(-2 * time.Hour)
	if !IsDue(&past, asOf, 24*time.Hour) {
		t.Fatal("overdue should be due (within horizon)")
	}
	futureFar := asOf.Add(48 * time.Hour)
	if IsDue(&futureFar, asOf, 24*time.Hour) {
		t.Fatal("far future beyond horizon should not be due")
	}
	futureNear := asOf.Add(12 * time.Hour)
	if !IsDue(&futureNear, asOf, 24*time.Hour) {
		t.Fatal("near future within horizon should be due")
	}
}

func TestResurface_StatusNotPending(t *testing.T) {
	ws := uuid.New()
	actor := uuid.New()
	eng := newFakeEngine()
	env := domain.Envelope{WorkspaceID: ws, Sensitivity: "internal", Scope: "organization"}

	now := time.Date(2026, 9, 12, 9, 0, 0, 0, time.UTC)
	df := DueFrame{Due: &now, Context: "tomorrow"}
	_, _ = StoreCommitment(context.Background(), eng, env, "I'll send you the proposal tomorrow", df, domain.Provenance{})

	// Manually flip status to done in fake storage
	eng.mu.Lock()
	for k, r := range eng.records {
		var cv commitmentValue
		_ = json.Unmarshal(r.Value, &cv)
		cv.Status = StatusDone
		b, _ := json.Marshal(cv)
		r.Value = b
		eng.records[k] = r
	}
	eng.mu.Unlock()

	list, _ := ListDueCommitments(context.Background(), eng, ws, actor, now)
	if len(list) != 0 {
		t.Fatalf("done status should not resurface, got %d", len(list))
	}
}

func TestResurface_ExplicitWorkspaceAndActor(t *testing.T) {
	ws := uuid.New()
	eng := newFakeEngine()
	_, err := ListDueCommitments(context.Background(), eng, uuid.Nil, uuid.New(), time.Now())
	if err == nil {
		t.Fatal("expected error for nil workspace")
	}
	_, err = ListDueCommitments(context.Background(), eng, ws, uuid.Nil, time.Now())
	if err == nil {
		t.Fatal("expected error for nil actor")
	}
}
