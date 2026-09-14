package application

import (
	"context"
	"encoding/json"
	"testing"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

func TestMemoryEngine_TaxonomyAndCategoryRecall(t *testing.T) {
	repo := &mockMemoryRepository{}
	bus := NewEventBus()
	engine := NewMemoryEngine(repo, nil, bus, 30.0)

	wsID := uuid.New()
	userID := uuid.New()

	// 1. Observe records across different personal taxonomy categories
	categories := []domain.PersonalCategory{
		domain.CategoryWhoIAm,
		domain.CategoryWhatImDoing,
		domain.CategoryWhatHappened,
		domain.CategoryWhatIKnow,
		domain.CategoryWhatIPromised,
		domain.CategoryWhatLearned,
		domain.CategoryWhatToDo,
	}

	for _, cat := range categories {
		env := domain.Envelope{
			WorkspaceID: wsID,
			OwnerID:     &userID,
			Scope:       "personal",
			Category:    cat,
		}
		val, _ := json.Marshal(map[string]string{"sample": string(cat)})
		err := engine.ObserveWithEnvelope(context.Background(), wsID, domain.LayerLongTerm, "key:"+string(cat), val, domain.Provenance{}, env)
		if err != nil {
			t.Fatalf("ObserveWithEnvelope failed for category %s: %v", cat, err)
		}
	}

	// 2. Verify Taxonomy Summary returns all 7 categories with correct counts
	summary, err := engine.GetTaxonomySummary(context.Background(), wsID)
	if err != nil {
		t.Fatalf("GetTaxonomySummary failed: %v", err)
	}

	if summary.Total != 7 {
		t.Errorf("expected total 7, got %d", summary.Total)
	}
	if len(summary.Categories) != 7 {
		t.Errorf("expected 7 categories in summary, got %d", len(summary.Categories))
	}

	for _, c := range summary.Categories {
		if c.Count != 1 {
			t.Errorf("expected count 1 for %s, got %d", c.Category, c.Count)
		}
		if len(c.Recent) != 1 {
			t.Errorf("expected 1 recent record for %s, got %d", c.Category, len(c.Recent))
		}
	}

	// 3. Test category-filtered recall
	promises, err := engine.RecallWithCategory(context.Background(), wsID, domain.LayerLongTerm, domain.CategoryWhatIPromised, "")
	if err != nil {
		t.Fatalf("RecallWithCategory failed: %v", err)
	}
	if len(promises) != 1 {
		t.Fatalf("expected 1 promise record, got %d", len(promises))
	}
	if promises[0].Category != domain.CategoryWhatIPromised {
		t.Errorf("expected category what_i_promised, got %s", promises[0].Category)
	}
}
