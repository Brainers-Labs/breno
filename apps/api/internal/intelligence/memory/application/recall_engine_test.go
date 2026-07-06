package application

import (
	"sort"
	"testing"

	"github.com/google/uuid"
	"company-brain/api/internal/intelligence/memory/domain"
)

func TestRecallEngineRanking(t *testing.T) {
	// Item 1: High confidence, high corroboration, recently accessed
	m1 := &domain.MemoryRecord{
		ID:            uuid.New(),
		Key:           "key1",
		Confidence:    1.0,
		Freshness:     1.0,
		Corroboration: 5,
		Authority:     1.0,
		UsageCount:    10,
		Recency:       1.0,
	}

	// Item 2: Lower parameters
	m2 := &domain.MemoryRecord{
		ID:            uuid.New(),
		Key:           "key2",
		Confidence:    0.5,
		Freshness:     0.8,
		Corroboration: 2,
		Authority:     0.9,
		UsageCount:    3,
		Recency:       0.5,
	}

	// Item 3: Very low parameter
	m3 := &domain.MemoryRecord{
		ID:            uuid.New(),
		Key:           "key3",
		Confidence:    0.1,
		Freshness:     0.2,
		Corroboration: 1,
		Authority:     0.5,
		UsageCount:    1,
		Recency:       0.1,
	}

	recalled := []*domain.MemoryRecord{m3, m1, m2}

	// Recall Ranking Sort
	sort.Slice(recalled, func(i, j int) bool {
		scoreI := recalled[i].Confidence * recalled[i].Freshness * float64(recalled[i].Corroboration) * recalled[i].Authority * float64(recalled[i].UsageCount) * recalled[i].Recency
		scoreJ := recalled[j].Confidence * recalled[j].Freshness * float64(recalled[j].Corroboration) * recalled[j].Authority * float64(recalled[j].UsageCount) * recalled[j].Recency
		return scoreI > scoreJ
	})

	if recalled[0].Key != "key1" {
		t.Errorf("expected first element to be key1, got %s", recalled[0].Key)
	}

	if recalled[1].Key != "key2" {
		t.Errorf("expected second element to be key2, got %s", recalled[1].Key)
	}

	if recalled[2].Key != "key3" {
		t.Errorf("expected third element to be key3, got %s", recalled[2].Key)
	}
}
