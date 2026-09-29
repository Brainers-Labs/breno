package application

import (
	"context"
	"encoding/json"
	"strings"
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

func (m *mockMemoryRepository) GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.MemoryRecord, error) {
	for _, rec := range m.records {
		if rec.OrgID == orgID && rec.ID == id {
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
	promoted, errGet := repo.GetRecordByID(context.Background(), recToPromote.OrgID, recToPromote.ID)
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

	cDecayed, _ := repo.GetRecordByID(context.Background(), recContested.OrgID, recContested.ID)
	pDecayed, _ := repo.GetRecordByID(context.Background(), recPreferred.OrgID, recPreferred.ID)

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

	err := engine.ProcessFeedback(context.Background(), rec.OrgID, rec.ID, "thumbs_up", "")
	if err != nil {
		t.Fatalf("feedback error: %v", err)
	}

	updated, _ := repo.GetRecordByID(context.Background(), rec.OrgID, rec.ID)
	if updated.Confidence <= 0.5 {
		t.Errorf("expected confidence to increase on thumbs_up, got %f", updated.Confidence)
	}
}

// A memory ID is not a capability: feedback naming another org's record must
// fail and leave that record untouched.
func TestProcessFeedbackIsTenantScoped(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	victim := &domain.MemoryRecord{ID: uuid.New(), OrgID: uuid.New(), Confidence: 0.5}
	_ = repo.SaveRecord(context.Background(), victim)

	attackerOrg := uuid.New()
	if err := engine.ProcessFeedback(context.Background(), attackerOrg, victim.ID, "thumbs_down", "overwritten"); err == nil {
		t.Fatal("expected cross-org feedback to fail")
	}
	if victim.Confidence != 0.5 {
		t.Errorf("cross-org feedback changed confidence to %f", victim.Confidence)
	}
	if _, err := engine.GetRecordByID(context.Background(), attackerOrg, victim.ID); err == nil {
		t.Error("expected cross-org GetRecordByID to report not found")
	}
}

func TestReinforceIsTenantScoped(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)

	victim := &domain.MemoryRecord{ID: uuid.New(), OrgID: uuid.New(), Confidence: 0.9, Status: domain.StatusValidated}
	_ = repo.SaveRecord(context.Background(), victim)

	attackerOrg := uuid.New()
	for i := 0; i < 3; i++ {
		_ = engine.Reinforce(context.Background(), attackerOrg, victim.ID, domain.SignalRejected, "", nil)
	}
	if victim.Status != domain.StatusValidated || victim.Confidence != 0.9 {
		t.Errorf("cross-org reinforce mutated record: status=%s confidence=%f", victim.Status, victim.Confidence)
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

type fixedSummarizer struct{}

func (fixedSummarizer) Summarize(_ context.Context, text string, _ int) (string, error) {
	return "digest of: " + text, nil
}

// Compression must never fold one person's private memories into a digest
// others can read: each visibility group gets its own digest.
func TestConsolidationDigestsKeepVisibility(t *testing.T) {
	repo := &mockMemoryRepository{}
	engine := NewMemoryEngine(repo, nil, NewEventBus(), 30.0)
	engine.SetSummarizer(fixedSummarizer{})
	org, alice := uuid.New(), uuid.New()
	past := time.Now().Add(-time.Hour)
	for _, r := range []*domain.MemoryRecord{
		{ID: uuid.New(), OrgID: org, Layer: domain.LayerWorking, Key: "qa:1", Value: json.RawMessage(`"alice secret"`), Scope: domain.ScopePrivate, OwnerID: &alice, ExpiresAt: &past},
		{ID: uuid.New(), OrgID: org, Layer: domain.LayerWorking, Key: "note:2", Value: json.RawMessage(`"team fact"`), Scope: domain.ScopeWorkspace, ExpiresAt: &past},
	} {
		_ = repo.SaveRecord(context.Background(), r)
	}

	if _, err := engine.Consolidate(domain.AsSystem(context.Background()), org); err != nil {
		t.Fatal(err)
	}

	var sawPrivate, sawShared bool
	for _, r := range repo.records {
		if r.Layer != domain.LayerLongTerm {
			continue
		}
		text := string(r.Value)
		switch {
		case r.Scope == domain.ScopePrivate && r.OwnerID != nil && *r.OwnerID == alice:
			sawPrivate = true
		case r.Scope == domain.ScopeWorkspace:
			sawShared = true
			if strings.Contains(text, "alice secret") {
				t.Fatal("a workspace digest contains a private memory")
			}
		}
	}
	if !sawPrivate || !sawShared {
		t.Fatalf("want one private and one shared digest, got private=%v shared=%v", sawPrivate, sawShared)
	}
}
