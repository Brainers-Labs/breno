package application

import (
	"context"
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

	for _, rec := range records {
		// Promotion rules: High confidence, high corroboration, frequently used
		if rec.UsageCount >= 5 && rec.Confidence >= 0.7 {
			errPromote := e.Promote(ctx, rec)
			if errPromote == nil {
				promotedCount++
			}
		} else if rec.ExpiresAt != nil && rec.ExpiresAt.Before(now) {
			// Expired and not promoted -> Prune
			errPrune := e.Prune(ctx, rec)
			if errPrune == nil {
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
