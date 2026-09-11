package commitment

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// MemoryEnginePort is the narrow port for commitment storage.
type MemoryEnginePort interface {
	ObserveWithEnvelope(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string, val json.RawMessage, prov domain.Provenance, env domain.Envelope) error
}

// StoreCommitment persists a commitment inside existing memory_records via ObserveWithEnvelope.
// It uses key commitment:<uuid>, value JSON, layer long_term, envelope explicit.
// ExpiresAt is not set via engine API yet; due lives in JSON (documented for future hardening).
func StoreCommitment(ctx context.Context, eng MemoryEnginePort, env domain.Envelope, text string, due DueFrame, prov domain.Provenance) (string, error) {
	if eng == nil {
		return "", fmt.Errorf("engine required")
	}
	if env.WorkspaceID == uuid.Nil {
		return "", fmt.Errorf("workspace_id required")
	}
	if text == "" {
		return "", fmt.Errorf("commitment text required")
	}
	id := uuid.New().String()
	key := Prefix + id
	now := time.Now()
	cv := commitmentValue{
		ID:            id,
		Text:          text,
		Due:           due.Due,
		Context:       due.Context,
		SourceEventID: due.SourceEventID,
		Status:        StatusPending,
		CreatedAt:     now,
	}
	val, err := json.Marshal(cv)
	if err != nil {
		return "", fmt.Errorf("marshal commitment: %w", err)
	}
	if env.Sensitivity == "" {
		env.Sensitivity = "internal"
	}
	if env.Scope == "" {
		env.Scope = "organization"
	}
	if err := eng.ObserveWithEnvelope(ctx, env.WorkspaceID, domain.LayerLongTerm, key, json.RawMessage(val), prov, env); err != nil {
		return "", err
	}
	slog.Info("commitment stored", slog.String("workspace_id", env.WorkspaceID.String()), slog.String("commitment_id", id), slog.Any("due", due.Due))
	return id, nil
}

// ParseDueWithEvent is helper to parse due and attach sourceEventID.
func ParseDueWithEvent(text, eventID string, now time.Time) DueFrame {
	df := ParseDue(text, now)
	df.SourceEventID = eventID
	if df.Context == "" && df.Due == nil {
		df.Context = text
	}
	return df
}
