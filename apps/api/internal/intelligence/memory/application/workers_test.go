package application

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// TestWorkerPassesCoverAllOrgs guards against the audit finding where the
// background workers only ever processed a single hardcoded org: every org
// with memory records must be consolidated, not just tenant 0001.
func TestWorkerPassesCoverAllOrgs(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)
	pool := NewWorkerPool(engine, slog.Default())

	orgA := uuid.New()
	orgB := uuid.New()

	// One promotable working-memory record per org.
	for _, orgID := range []uuid.UUID{orgA, orgB} {
		rec := &domain.MemoryRecord{
			ID:         uuid.New(),
			OrgID:      orgID,
			Layer:      domain.LayerWorking,
			Key:        "promote-me",
			Value:      json.RawMessage(`"val"`),
			Confidence: 0.9,
			UsageCount: 10,
			Status:     domain.StatusObserved,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		}
		if err := repo.SaveRecord(context.Background(), rec); err != nil {
			t.Fatalf("failed to seed record for org %s: %v", orgID, err)
		}
	}

	pool.runConsolidationPass(context.Background())

	for _, orgID := range []uuid.UUID{orgA, orgB} {
		records, err := repo.ListRecords(context.Background(), orgID, domain.LayerLongTerm)
		if err != nil {
			t.Fatalf("failed to list records for org %s: %v", orgID, err)
		}
		if len(records) != 1 {
			t.Errorf("expected org %s record to be promoted to long-term by consolidation pass, found %d long-term records", orgID, len(records))
		}
	}
}

// TestWorkerDecayPassCoversAllOrgs verifies the adaptive decay pass touches
// contested records across every org, not a single hardcoded tenant.
func TestWorkerDecayPassCoversAllOrgs(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)
	pool := NewWorkerPool(engine, slog.Default())

	orgA := uuid.New()
	orgB := uuid.New()

	var recs []*domain.MemoryRecord
	for _, orgID := range []uuid.UUID{orgA, orgB} {
		rec := &domain.MemoryRecord{
			ID:         uuid.New(),
			OrgID:      orgID,
			Layer:      domain.LayerLongTerm,
			Key:        "contested",
			Confidence: 0.9,
			Status:     domain.StatusContested,
			UpdatedAt:  time.Now().Add(-10 * 24 * time.Hour),
		}
		if err := repo.SaveRecord(context.Background(), rec); err != nil {
			t.Fatalf("failed to seed record for org %s: %v", orgID, err)
		}
		recs = append(recs, rec)
	}

	pool.runDecayPass(context.Background())

	for _, rec := range recs {
		decayed, err := repo.GetRecordByID(context.Background(), rec.OrgID, rec.ID)
		if err != nil {
			t.Fatalf("failed to fetch record for org %s: %v", rec.OrgID, err)
		}
		if decayed.Confidence >= 0.9 {
			t.Errorf("expected confidence of org %s record to decay, got %f", rec.OrgID, decayed.Confidence)
		}
	}
}
