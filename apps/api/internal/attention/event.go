package attention

import (
	"time"

	"github.com/google/uuid"
)

// CapturedEvent is the normalized input to the attention engine.
// It reuses the capture_service / connector normalization output as the
// "captured content" event for Phase 2 — no screenshot/OCR types.
// Every field carries the workspace boundary explicitly (arch §4).
type CapturedEvent struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ActorID     uuid.UUID `json:"actor_id"`
	Content     string    `json:"content"`
	Title       string    `json:"title"`
	Source      string    `json:"source"`
	SourceURL   string    `json:"source_url"`
	CapturedAt  time.Time `json:"captured_at"`
}

// Validate checks mandatory fields before scoring.
func (e CapturedEvent) Validate() error {
	if e.WorkspaceID == uuid.Nil {
		return ErrMissingWorkspace
	}
	if e.ActorID == uuid.Nil {
		return ErrMissingActor
	}
	if e.Content == "" && e.Title == "" {
		return ErrEmptyContent
	}
	return nil
}
