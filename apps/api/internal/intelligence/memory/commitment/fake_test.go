package commitment

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

type fakeEngine struct {
	mu      sync.Mutex
	records map[string]*domain.MemoryRecord // key -> record
}

func newFakeEngine() *fakeEngine {
	return &fakeEngine{records: make(map[string]*domain.MemoryRecord)}
}

func (f *fakeEngine) ObserveWithEnvelope(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, key string, val json.RawMessage, prov domain.Provenance, env domain.Envelope) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	rec := &domain.MemoryRecord{
		ID:             uuid.New(),
		OrgID:          orgID,
		WorkspaceID:    env.WorkspaceID,
		OwnerID:        env.OwnerID,
		Source:         env.Source,
		Sensitivity:    env.Sensitivity,
		Permissions:    env.Permissions,
		Scope:          env.Scope,
		Layer:          layer,
		Key:            key,
		Value:          val,
		Status:         domain.StatusObserved,
		Provenance:     prov,
		CreatedAt:      now,
		UpdatedAt:      now,
		LastAccessedAt: now,
	}
	if rec.WorkspaceID == uuid.Nil {
		rec.WorkspaceID = orgID
	}
	if rec.Sensitivity == "" {
		rec.Sensitivity = "internal"
	}
	if rec.Scope == "" {
		rec.Scope = "organization"
	}
	// If value has due, set ExpiresAt for test hardening (mirrors spec)
	var cv commitmentValue
	if json.Unmarshal(val, &cv) == nil && cv.Due != nil {
		rec.ExpiresAt = cv.Due
	}
	f.records[key] = rec
	return nil
}

func (f *fakeEngine) Recall(ctx context.Context, orgID uuid.UUID, layer domain.MemoryLayer, query string) ([]*domain.MemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.MemoryRecord
	for _, r := range f.records {
		if r.OrgID != orgID {
			continue
		}
		if r.Layer != layer {
			continue
		}
		if query != "" {
			// prefix query
			if len(r.Key) < len(query) {
				continue
			}
			match := r.Key[:len(query)] == query
			if !match {
				// also substring in key
				found := false
				if len(query) > 0 {
					// simple contains for Prefix "commitment:"
					if len(r.Key) >= len(Prefix) && r.Key[:len(Prefix)] == Prefix && query == Prefix {
						found = true
					}
				}
				if !found {
					continue
				}
			}
		}
		// copy
		c := *r
		out = append(out, &c)
	}
	return out, nil
}

type fakeArtifactFinder struct {
	keyword string
	docID   string
}

func (f *fakeArtifactFinder) FindArtifact(_ context.Context, _ uuid.UUID, text string) (string, bool) {
	if f.keyword != "" && containsFold(text, f.keyword) {
		return f.docID, true
	}
	return "", false
}

func containsFold(s, substr string) bool {
	sLow := ""
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			sLow += string(r + 32)
		} else {
			sLow += string(r)
		}
	}
	subLow := ""
	for _, r := range substr {
		if r >= 'A' && r <= 'Z' {
			subLow += string(r + 32)
		} else {
			subLow += string(r)
		}
	}
	return len(sLow) >= len(subLow) && searchContains(sLow, subLow)
}

func searchContains(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
