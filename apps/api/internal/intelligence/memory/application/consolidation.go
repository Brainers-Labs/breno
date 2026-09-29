package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

type ConsolidationJobReport struct {
	JobID         uuid.UUID `json:"job_id"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at"`
	PromotedCount int       `json:"promoted_count"`
	PrunedCount   int       `json:"pruned_count"`
	DurationMS    int       `json:"duration_ms"`
}

func (e *MemoryEngine) Consolidate(ctx context.Context, orgID uuid.UUID) (*ConsolidationJobReport, error) {
	startedAt := time.Now()
	jobID := uuid.New()

	// List working memory records
	records, err := e.repo.ListRecords(ctx, orgID, domain.LayerWorking)
	if err != nil {
		return nil, fmt.Errorf("failed to list working memory records: %w", err)
	}

	promotedCount := 0
	prunedCount := 0
	now := time.Now()

	var expiring []*domain.MemoryRecord
	for _, rec := range records {
		// Promotion rules: High confidence, high corroboration, frequently used
		if rec.UsageCount >= 5 && rec.Confidence >= 0.7 {
			errPromote := e.Promote(ctx, rec)
			if errPromote == nil {
				promotedCount++
			}
		} else if rec.ExpiresAt != nil && rec.ExpiresAt.Before(now) {
			expiring = append(expiring, rec)
		}
	}

	// Compression (P3.4): before pruning, condense the expiring batch into
	// one durable long-term digest so the knowledge outlives the TTL in
	// summarized form. Compression failure never blocks pruning — TTL
	// hygiene wins, and the loss is logged via the pruned events.
	if len(expiring) > 0 {
		// Compress per visibility group so a digest never mixes one person's
		// private memories into something others can read.
		groups := map[uuid.UUID][]*domain.MemoryRecord{}
		for _, rec := range expiring {
			owner := uuid.Nil
			if rec.IsPrivate() && rec.OwnerID != nil {
				owner = *rec.OwnerID
			}
			groups[owner] = append(groups[owner], rec)
		}
		for owner, recs := range groups {
			e.compressExpiring(ctx, orgID, owner, recs, now)
		}
		for _, rec := range expiring {
			if err := e.Prune(ctx, rec); err == nil {
				prunedCount++
			}
		}
	}

	finishedAt := time.Now()
	durationMS := int(finishedAt.Sub(startedAt).Milliseconds())

	report := &ConsolidationJobReport{
		JobID:         jobID,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		PromotedCount: promotedCount,
		PrunedCount:   prunedCount,
		DurationMS:    durationMS,
	}

	// Insert consolidation job into Postgres
	if e.db != nil {
		query := `
			INSERT INTO memory_consolidation_jobs (id, started_at, finished_at, promoted_count, pruned_count, duration_ms)
			VALUES ($1, $2, $3, $4, $5, $6)`
		_, _ = e.db.Exec(ctx, query, jobID, startedAt, finishedAt, promotedCount, prunedCount, durationMS)
	}

	return report, nil
}

func (e *MemoryEngine) Promote(ctx context.Context, rec *domain.MemoryRecord) error {
	// Transition status & layer
	rec.Layer = domain.LayerLongTerm
	rec.Status = domain.StatusValidated
	rec.ExpiresAt = nil // Remove TTL so it doesn't expire
	rec.UpdatedAt = time.Now()

	err := e.repo.SaveRecord(ctx, rec)
	if err != nil {
		return err
	}

	e.bus.Publish(domain.MemoryDomainEvent{
		ID:        uuid.New(),
		OrgID:     rec.OrgID,
		Type:      domain.EventMemoryValidated,
		Payload:   rec,
		Timestamp: time.Now(),
	})
	return nil
}

func (e *MemoryEngine) Prune(ctx context.Context, rec *domain.MemoryRecord) error {
	// Hard delete or status shift
	err := e.repo.DeleteRecord(ctx, rec.OrgID, rec.Layer, rec.Key)
	if err != nil {
		return err
	}

	e.bus.Publish(domain.MemoryDomainEvent{
		ID:        uuid.New(),
		OrgID:     rec.OrgID,
		Type:      domain.EventMemoryForgotten,
		Payload:   rec,
		Timestamp: time.Now(),
	})
	return nil
}

func (e *MemoryEngine) Archive(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) error {
	rec, err := e.repo.GetRecord(ctx, orgID, layer, key)
	if err != nil {
		return err
	}

	rec.Status = domain.StatusArchived
	rec.UpdatedAt = time.Now()

	return e.repo.SaveRecord(ctx, rec)
}

// compressExpiring summarizes a batch of expiring working memories into a
// single long-term digest record (hierarchical compression, P3.4). The batch
// is all workspace memories (owner == uuid.Nil) or all one person's private
// memories, and the digest keeps that same visibility. No-op without a
// summarizer.
func (e *MemoryEngine) compressExpiring(ctx context.Context, orgID, owner uuid.UUID, recs []*domain.MemoryRecord, now time.Time) {
	if e.summarizer == nil {
		return
	}
	var b []byte
	for _, r := range recs {
		b = append(b, r.Value...)
		b = append(b, '\n')
	}
	const inputCap = 12000
	if len(b) > inputCap {
		b = b[:inputCap]
	}
	summary, err := e.summarizer.Summarize(ctx, string(b), 220)
	if err != nil || summary == "" {
		return
	}
	val, err := json.Marshal(map[string]interface{}{
		"digest":       summary,
		"source_count": len(recs),
		"period_end":   now.Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	key := "digest:" + now.Format("2006-01-02T15")
	env := domain.Envelope{WorkspaceID: orgID, Sensitivity: "internal", Scope: domain.ScopeWorkspace, Permissions: json.RawMessage(`{}`)}
	if owner != uuid.Nil {
		key += ":" + owner.String()
		env.OwnerID = &owner
		env.Scope = domain.ScopePrivate
	}
	_ = e.ObserveWithEnvelope(ctx, orgID, domain.LayerLongTerm, key, val, domain.Provenance{
		Reason: fmt.Sprintf("compressed %d expiring working memories", len(recs)),
	}, env)
}
