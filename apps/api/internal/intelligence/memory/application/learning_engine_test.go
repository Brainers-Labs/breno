package application

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

type mockMemoryRepository struct {
	records []*domain.MemoryRecord
	signals []*domain.KnowledgeSignal
}

func (m *mockMemoryRepository) SaveRecord(ctx context.Context, r *domain.MemoryRecord) error {
	for idx, rec := range m.records {
		if rec.ID == r.ID {
			m.records[idx] = r
			return nil
		}
	}
	m.records = append(m.records, r)
	return nil
}

func (m *mockMemoryRepository) GetRecord(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) (*domain.MemoryRecord, error) {
	for _, rec := range m.records {
		if rec.OrgID == orgID && rec.Layer == layer && rec.Key == key {
			return rec, nil
		}
	}
	return nil, fmtError("not found")
}

func (m *mockMemoryRepository) GetRecordByID(ctx context.Context, id uuid.UUID) (*domain.MemoryRecord, error) {
	for _, rec := range m.records {
		if rec.ID == id {
			return rec, nil
		}
	}
	return nil, fmtError("not found")
}

func (m *mockMemoryRepository) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string) error {
	var remaining []*domain.MemoryRecord
	for _, rec := range m.records {
		if rec.OrgID == orgID && rec.Layer == layer && rec.Key == key {
			continue
		}
		remaining = append(remaining, rec)
	}
	m.records = remaining
	return nil
}

func (m *mockMemoryRepository) ListRecords(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer) ([]*domain.MemoryRecord, error) {
	var results []*domain.MemoryRecord
	for _, rec := range m.records {
		if rec.OrgID == orgID && rec.Layer == layer {
			results = append(results, rec)
		}
	}
	return results, nil
}

func (m *mockMemoryRepository) ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, allowedSensitivities []string) ([]*domain.MemoryRecord, error) {
	if len(allowedSensitivities) == 0 {
		return m.ListRecords(ctx, orgID, layer)
	}
	allowed := map[string]bool{}
	for _, s := range allowedSensitivities {
		allowed[s] = true
	}
	var results []*domain.MemoryRecord
	for _, rec := range m.records {
		if rec.OrgID == orgID && rec.Layer == layer && allowed[rec.Sensitivity] {
			results = append(results, rec)
		}
	}
	return results, nil
}

func (m *mockMemoryRepository) ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category domain.PersonalCategory, limit int) ([]*domain.MemoryRecord, error) {
	var results []*domain.MemoryRecord
	for _, rec := range m.records {
		if rec.WorkspaceIDOrOrg() == workspaceID && rec.Category == category {
			results = append(results, rec)
			if limit > 0 && len(results) >= limit {
				break
			}
		}
	}
	return results, nil
}

func (m *mockMemoryRepository) GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[domain.PersonalCategory]int, error) {
	counts := make(map[domain.PersonalCategory]int)
	for _, cat := range domain.AllPersonalCategories {
		counts[cat] = 0
	}
	for _, rec := range m.records {
		if rec.WorkspaceIDOrOrg() == workspaceID && rec.Category != "" {
			counts[rec.Category]++
		}
	}
	return counts, nil
}

func (m *mockMemoryRepository) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	var orgIDs []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, rec := range m.records {
		if !seen[rec.OrgID] {
			seen[rec.OrgID] = true
			orgIDs = append(orgIDs, rec.OrgID)
		}
	}
	return orgIDs, nil
}

func (m *mockMemoryRepository) SaveDecision(ctx context.Context, d *domain.DecisionMemory) error {
	return nil
}

func (m *mockMemoryRepository) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.DecisionMemory, error) {
	return nil, nil
}

func (m *mockMemoryRepository) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.DecisionMemory, error) {
	return nil, nil
}

func (m *mockMemoryRepository) SaveExecution(ctx context.Context, e *domain.ExecutionMemory) error {
	return nil
}

func (m *mockMemoryRepository) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.ExecutionMemory, error) {
	return nil, nil
}

func (m *mockMemoryRepository) SaveConversation(ctx context.Context, c *domain.ConversationMemory) error {
	return nil
}

func (m *mockMemoryRepository) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*domain.ConversationMemory, error) {
	return nil, nil
}

func (m *mockMemoryRepository) SaveSignal(ctx context.Context, s *domain.KnowledgeSignal) error {
	m.signals = append(m.signals, s)
	return nil
}

func (m *mockMemoryRepository) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*domain.KnowledgeSignal, error) {
	return m.signals, nil
}

func (m *mockMemoryRepository) ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error {
	return nil
}

func fmtError(msg string) error {
	return &mockError{msg}
}

type mockError struct {
	msg string
}

func (e *mockError) Error() string {
	return e.msg
}

func TestConsolidationPromotion(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	orgID := uuid.New()
	recToPromote := &domain.MemoryRecord{
		ID:         uuid.New(),
		OrgID:      orgID,
		Layer:      domain.LayerWorking,
		Key:        "key1",
		Value:      json.RawMessage(`"val1"`),
		Confidence: 0.85,
		UsageCount: 10,
		Status:     domain.StatusObserved,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	recToPrune := &domain.MemoryRecord{
		ID:         uuid.New(),
		OrgID:      orgID,
		Layer:      domain.LayerWorking,
		Key:        "key2",
		Value:      json.RawMessage(`"val2"`),
		Confidence: 0.3,
		UsageCount: 1,
		Status:     domain.StatusObserved,
		CreatedAt:  time.Now().Add(-5 * time.Hour),
		UpdatedAt:  time.Now().Add(-5 * time.Hour),
	}
	ttl := time.Now().Add(-1 * time.Hour)
	recToPrune.ExpiresAt = &ttl

	_ = repo.SaveRecord(context.Background(), recToPromote)
	_ = repo.SaveRecord(context.Background(), recToPrune)

	report, err := engine.Consolidate(context.Background(), orgID)
	if err != nil {
		t.Fatalf("unexpected consolidation error: %v", err)
	}

	if report.PromotedCount != 1 {
		t.Errorf("expected 1 promoted record, got %d", report.PromotedCount)
	}
	if report.PrunedCount != 1 {
		t.Errorf("expected 1 pruned record, got %d", report.PrunedCount)
	}

	// Verify layers
	promoted, errGet := repo.GetRecordByID(context.Background(), recToPromote.ID)
	if errGet != nil {
		t.Fatalf("failed to fetch promoted record: %v", errGet)
	}
	if promoted.Layer != domain.LayerLongTerm {
		t.Errorf("expected promoted layer to be LongTerm, got %s", promoted.Layer)
	}
}

func TestAdaptiveDecay(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	orgID := uuid.New()
	recContested := &domain.MemoryRecord{
		ID:         uuid.New(),
		OrgID:      orgID,
		Layer:      domain.LayerLongTerm,
		Key:        "contested",
		Confidence: 0.9,
		Status:     domain.StatusContested,
		UpdatedAt:  time.Now().Add(-10 * 24 * time.Hour), // 10 days ago
	}

	recPreferred := &domain.MemoryRecord{
		ID:         uuid.New(),
		OrgID:      orgID,
		Layer:      domain.LayerLongTerm,
		Key:        "preferred",
		Confidence: 0.9,
		Status:     domain.StatusPreferred,
		UpdatedAt:  time.Now().Add(-10 * 24 * time.Hour),
	}

	_ = repo.SaveRecord(context.Background(), recContested)
	_ = repo.SaveRecord(context.Background(), recPreferred)

	err := engine.ApplyAdaptiveDecay(context.Background(), orgID)
	if err != nil {
		t.Fatalf("decay error: %v", err)
	}

	cDecayed, _ := repo.GetRecordByID(context.Background(), recContested.ID)
	pDecayed, _ := repo.GetRecordByID(context.Background(), recPreferred.ID)

	if cDecayed.Confidence >= 0.9 {
		t.Errorf("expected contested confidence to decay, got %f", cDecayed.Confidence)
	}

	// Contested decays much faster than preferred
	if cDecayed.Confidence >= pDecayed.Confidence {
		t.Errorf("expected contested score (%f) to decay faster than preferred (%f)", cDecayed.Confidence, pDecayed.Confidence)
	}
}

func TestReinforcementAndFeedback(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	rec := &domain.MemoryRecord{
		ID:         uuid.New(),
		OrgID:      uuid.New(),
		Confidence: 0.5,
	}
	_ = repo.SaveRecord(context.Background(), rec)

	err := engine.ProcessFeedback(context.Background(), rec.ID, "thumbs_up", "")
	if err != nil {
		t.Fatalf("feedback error: %v", err)
	}

	updated, _ := repo.GetRecordByID(context.Background(), rec.ID)
	if updated.Confidence <= 0.5 {
		t.Errorf("expected confidence to increase on thumbs_up, got %f", updated.Confidence)
	}
}

func TestPatternDiscovery(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	orgID := uuid.New()
	patterns, err := engine.DiscoverPatterns(context.Background(), orgID)
	if err != nil {
		t.Fatalf("pattern discovery failed: %v", err)
	}

	if len(patterns) != 4 {
		t.Errorf("expected 4 patterns to be discovered, got %d", len(patterns))
	}
}
