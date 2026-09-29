package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"

	"github.com/google/uuid"
)

// RememberOutcome says what remembering a fact did.
type RememberOutcome string

const (
	RememberCreated      RememberOutcome = "created"
	RememberCorroborated RememberOutcome = "corroborated"
	RememberSuperseded   RememberOutcome = "superseded"
)

// RememberResult is the stored version and, when it replaced one, the old one.
type RememberResult struct {
	Outcome  RememberOutcome      `json:"outcome"`
	Record   *domain.MemoryRecord `json:"record"`
	Previous *domain.MemoryRecord `json:"previous,omitempty"`
}

// RememberFact records a durable fact without ever silently overwriting a
// different one (docs 06 §9): the same value corroborates the current
// version; a different value supersedes it, keeping the old version with its
// validity window; a new key creates the fact. validFrom (optional) is when
// the fact became true — defaults to now.
func (e *MemoryEngine) RememberFact(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string, val json.RawMessage, prov domain.Provenance, env domain.Envelope, validFrom *time.Time) (*RememberResult, error) {
	temporal, ok := e.repo.(domain.TemporalRepository)
	current, err := e.repo.GetRecord(ctx, orgID, layer, key)
	if err != nil || current == nil || !ok || layer == domain.LayerWorking {
		rec := e.newRecord(orgID, layer, key, val, prov, env)
		if validFrom != nil {
			rec.ValidFrom = *validFrom
		}
		if err := e.store(ctx, rec); err != nil {
			return nil, err
		}
		return &RememberResult{Outcome: RememberCreated, Record: rec}, nil
	}

	now := time.Now()
	if sameJSON(current.Value, val) {
		current.Corroboration++
		current.Confidence = minFloat(1, current.Confidence+0.05)
		current.LastAccessedAt = now
		if err := e.repo.SaveRecord(ctx, current); err != nil {
			return nil, err
		}
		return &RememberResult{Outcome: RememberCorroborated, Record: current}, nil
	}

	next := &domain.MemoryRecord{
		ID: uuid.New(), OrgID: orgID, WorkspaceID: env.WorkspaceID, OwnerID: env.OwnerID, Source: env.Source,
		Sensitivity: env.Sensitivity, Permissions: env.Permissions, Scope: env.Scope, Category: env.Category,
		Layer: layer, Key: key, Value: val, Status: domain.StatusObserved, Confidence: 1, Corroboration: 1,
		Freshness: 1, Authority: 1, Recency: 1, DecayScore: 1, Provenance: prov,
		LastAccessedAt: now, CreatedAt: now, UpdatedAt: now, ObservedAt: now, ValidFrom: now,
	}
	if validFrom != nil {
		next.ValidFrom = *validFrom
	}
	if next.WorkspaceID == uuid.Nil {
		next.WorkspaceID = orgID
	}
	if err := temporal.SupersedeRecord(ctx, current, next); err != nil {
		return nil, err
	}
	e.embedAsync(next)
	e.bus.Publish(domain.MemoryDomainEvent{ID: uuid.New(), OrgID: orgID, Type: domain.EventMemoryCreated, Payload: next, Timestamp: now})
	return &RememberResult{Outcome: RememberSuperseded, Record: next, Previous: current}, nil
}

// History returns every version of a fact, oldest first.
func (e *MemoryEngine) History(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) ([]*domain.MemoryRecord, error) {
	t, ok := e.repo.(domain.TemporalRepository)
	if !ok {
		return nil, errors.New("memory history is not available")
	}
	return t.ListVersions(ctx, orgID, layer, key)
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b))
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return bytes.Equal(ja, jb)
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// ValidAt lists durable facts that were true at t (docs 06 §7).
func (e *MemoryEngine) ValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*domain.MemoryRecord, error) {
	tr, ok := e.repo.(domain.TemporalRepository)
	if !ok {
		return nil, nil
	}
	return tr.ListValidAt(ctx, orgID, t, limit)
}

// ChangedSince lists durable facts that started or stopped being true since.
func (e *MemoryEngine) ChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*domain.MemoryRecord, error) {
	tr, ok := e.repo.(domain.TemporalRepository)
	if !ok {
		return nil, nil
	}
	return tr.ListChangedSince(ctx, orgID, since, limit)
}

// SupersedeDecision marks oldID as replaced by newID (docs 07: Decision
// SUPERSEDES Decision). Both must be in the workspace.
func (e *MemoryEngine) SupersedeDecision(ctx context.Context, orgID, oldID, newID uuid.UUID) error {
	old, err := e.repo.GetDecision(ctx, orgID, oldID)
	if err != nil || old == nil {
		return domain.ErrNotFound
	}
	old.Status = "superseded"
	old.SupersededBy = &newID
	old.UpdatedAt = time.Now()
	return e.repo.SaveDecision(ctx, old)
}
