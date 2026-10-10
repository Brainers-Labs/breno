package integration

import (
	"context"
	"os"
	"testing"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// fakeProvider returns canned minutes JSON so the meeting extraction is exercised
// without a live LLM.
type fakeProvider struct{ json string }

func (f *fakeProvider) Generate(_ context.Context, _ aiProviders.GenerateRequest) (aiProviders.GenerateResponse, error) {
	return aiProviders.GenerateResponse{Content: f.json}, nil
}
func (f *fakeProvider) Health(_ context.Context) error { return nil }
func (f *fakeProvider) Name() string                   { return "fake" }

// nopIngestor swallows the best-effort transcript ingestion.
type nopIngestor struct{}

func (nopIngestor) IngestTextWithID(_ context.Context, _, _, _, _ string) (string, error) {
	return "", nil
}

// TestMeetings_Lifecycle exercises PE Phase E against a live DB: a transcript
// becomes minutes (summary + decisions + owned action items), items toggle, an
// empty transcript is refused, and audio without a transcriber fails cleanly.
func TestMeetings_Lifecycle(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	client := &postgres.Client{Pool: pool}

	orgID := uuid.New()
	userID := uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM meeting_action_items WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM meetings WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, orgID)
	})
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Meet Org')`, orgID)

	provider := &fakeProvider{json: "```json\n" + `{
		"summary": "The team planned Q3.",
		"decisions": ["Ship mobile first", "Postpone analytics"],
		"action_items": [
			{"text": "Own the API integration", "owner": "Tom"},
			{"text": "Prepare marketing plan", "owner": "Priya"},
			{"text": "   ", "owner": ""}
		]
	}` + "\n```"}
	svc := meetings.NewService(client, provider, nopIngestor{})

	// Create from transcript.
	m, err := svc.CreateFromTranscript(ctx, orgID, userID, "Q3 Planning", "Sarah: let's plan Q3...")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if m.Summary == "" || len(m.Decisions) != 2 {
		t.Fatalf("unexpected minutes: %+v", m)
	}
	// The blank action item is dropped; two real ones remain, owners preserved.
	if len(m.ActionItems) != 2 {
		t.Fatalf("expected 2 action items, got %d", len(m.ActionItems))
	}
	if m.ActionItems[0].Owner != "Tom" || m.ActionItems[0].Status != "open" {
		t.Fatalf("unexpected first item: %+v", m.ActionItems[0])
	}

	// Toggle an item done and confirm on read.
	itemID := uuid.MustParse(m.ActionItems[0].ID)
	if err := svc.SetActionItemStatus(ctx, orgID, itemID, "done"); err != nil {
		t.Fatalf("set status: %v", err)
	}
	got, err := svc.GetMeeting(ctx, orgID, uuid.MustParse(m.ID))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	// By id, not by position: the read has no promised order beyond
	// created_at, which is the same instant for every item of the meeting.
	var toggled *meetings.ActionItem
	for i := range got.ActionItems {
		if got.ActionItems[i].ID == itemID.String() {
			toggled = &got.ActionItems[i]
		}
	}
	if toggled == nil || toggled.Status != "done" || got.Transcript == "" {
		t.Fatalf("detail mismatch: %+v", got.ActionItems)
	}

	// List shows one meeting with one open item remaining.
	list, err := svc.ListMeetings(ctx, orgID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v (n=%d)", err, len(list))
	}
	if list[0].OpenItems != 1 {
		t.Fatalf("expected 1 open item, got %d", list[0].OpenItems)
	}

	// A cross-org read is not found.
	if _, err := svc.GetMeeting(ctx, uuid.New(), uuid.MustParse(m.ID)); err != meetings.ErrMeetingNotFound {
		t.Fatalf("expected ErrMeetingNotFound cross-org, got %v", err)
	}

	// Empty transcript refused.
	if _, err := svc.CreateFromTranscript(ctx, orgID, userID, "x", "   "); err != meetings.ErrEmptyTranscript {
		t.Fatalf("expected ErrEmptyTranscript, got %v", err)
	}

	// Audio with no transcriber wired fails cleanly.
	if _, err := svc.CreateFromAudio(ctx, orgID, userID, "x", "/tmp/none.mp3"); err != meetings.ErrTranscriptionUnavailable {
		t.Fatalf("expected ErrTranscriptionUnavailable, got %v", err)
	}
}
