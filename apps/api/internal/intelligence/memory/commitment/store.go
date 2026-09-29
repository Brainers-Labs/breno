package commitment

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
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
		env.Scope = domain.ScopeWorkspace
	}
	if env.Category == "" {
		env.Category = domain.CategoryWhatIPromised
	}
	if err := eng.ObserveWithEnvelope(ctx, env.WorkspaceID, domain.LayerLongTerm, key, json.RawMessage(val), prov, env); err != nil {
		return "", err
	}
	slog.Info("commitment stored", slog.String("workspace_id", env.WorkspaceID.String()), slog.String("commitment_id", id), slog.Any("due", due.Due))
	return id, nil
}

// StoreCommitmentWithArtifact persists a commitment and associates an existing artifact/document.
func StoreCommitmentWithArtifact(ctx context.Context, eng MemoryEnginePort, env domain.Envelope, text string, due DueFrame, prov domain.Provenance, artifactID, artifactTitle string) (string, error) {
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
	if artifactID != "" {
		cv.ArtifactID = &artifactID
	}
	if artifactTitle != "" {
		cv.ArtifactTitle = &artifactTitle
	}

	val, err := json.Marshal(cv)
	if err != nil {
		return "", fmt.Errorf("marshal commitment: %w", err)
	}
	if env.Sensitivity == "" {
		env.Sensitivity = "internal"
	}
	if env.Scope == "" {
		env.Scope = domain.ScopeWorkspace
	}
	if env.Category == "" {
		env.Category = domain.CategoryWhatIPromised
	}
	if err := eng.ObserveWithEnvelope(ctx, env.WorkspaceID, domain.LayerLongTerm, key, json.RawMessage(val), prov, env); err != nil {
		return "", err
	}
	slog.Info("commitment stored with artifact", slog.String("workspace_id", env.WorkspaceID.String()), slog.String("commitment_id", id), slog.String("artifact_id", artifactID))
	return id, nil
}

// UpdateCommitmentStatus updates the status of a commitment (e.g. done,
// dismissed), and optionally its due date — "snooze" is a later due with the
// status reset to pending, so it drops out of ListDueWithHorizon's "due
// within X" briefing until the new date approaches, then reappears exactly
// like any other pending commitment. due == nil leaves the due date as is.
func UpdateCommitmentStatus(ctx context.Context, eng MemoryEnginePort, rec Recaller, workspaceID uuid.UUID, commitmentID string, status string, due *time.Time) error {
	if eng == nil || rec == nil {
		return fmt.Errorf("engine and recaller required")
	}
	cleanID := strings.TrimPrefix(commitmentID, Prefix)
	records, err := rec.Recall(ctx, workspaceID, domain.LayerLongTerm, Prefix+cleanID)
	if err != nil || len(records) == 0 {
		return fmt.Errorf("commitment %s not found", commitmentID)
	}
	r := records[0]
	cv, err := parseCommitmentValue(r.Value)
	if err != nil {
		return fmt.Errorf("parse commitment value: %w", err)
	}
	cv.Status = status
	if due != nil {
		cv.Due = due
	}
	val, err := json.Marshal(cv)
	if err != nil {
		return fmt.Errorf("marshal updated commitment: %w", err)
	}
	env := domain.Envelope{
		WorkspaceID: workspaceID,
		Scope:       r.Scope,
		Category:    domain.CategoryWhatIPromised,
		Sensitivity: r.Sensitivity,
	}
	reason := "status_update"
	if due != nil {
		reason = "snoozed"
	}
	return eng.ObserveWithEnvelope(ctx, workspaceID, domain.LayerLongTerm, r.Key, json.RawMessage(val), domain.Provenance{Reason: reason}, env)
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
