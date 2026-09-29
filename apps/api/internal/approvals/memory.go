package approvals

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemoryRepository is an in-process Repository with the SQL semantics that
// matter (org scoping, one open approval per subject, the conditional
// pending→decided update). For tests and local tooling.
type MemoryRepository struct {
	mu   sync.Mutex
	rows map[uuid.UUID]*Approval
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{rows: map[uuid.UUID]*Approval{}}
}

func (m *MemoryRepository) Create(_ context.Context, a *Approval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.rows {
		if x.Status == StatusPending && x.SubjectType == a.SubjectType && x.SubjectID == a.SubjectID {
			return errors.New("duplicate open approval")
		}
	}
	c := *a
	m.rows[a.ID] = &c
	return nil
}

func (m *MemoryRepository) Get(_ context.Context, orgID, id uuid.UUID) (*Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.rows[id]
	if !ok || a.OrgID != orgID {
		return nil, ErrNotFound
	}
	c := *a
	return &c, nil
}

func (m *MemoryRepository) List(_ context.Context, orgID uuid.UUID, statuses []Status, _ int) ([]*Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Approval
	for _, a := range m.rows {
		if a.OrgID != orgID {
			continue
		}
		match := len(statuses) == 0
		for _, s := range statuses {
			match = match || a.Status == s
		}
		if match {
			c := *a
			out = append(out, &c)
		}
	}
	return out, nil
}

func (m *MemoryRepository) Decide(_ context.Context, orgID, id uuid.UUID, status Status, by uuid.UUID, note string, now time.Time) (*Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.rows[id]
	if !ok || a.OrgID != orgID || a.Status != StatusPending || !now.Before(a.ExpiresAt) {
		return nil, ErrNotPending
	}
	a.Status, a.DecidedBy, a.DecidedAt, a.DecisionNote = status, &by, &now, note
	c := *a
	return &c, nil
}

func (m *MemoryRepository) Close(_ context.Context, orgID, id uuid.UUID, status Status) (*Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.rows[id]
	if !ok || a.OrgID != orgID || a.Status != StatusPending {
		return nil, ErrNotPending
	}
	a.Status = status
	c := *a
	return &c, nil
}

func (m *MemoryRepository) DuePending(_ context.Context, orgID uuid.UUID, now time.Time) ([]*Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Approval
	for _, a := range m.rows {
		if a.OrgID == orgID && a.Status == StatusPending && !now.Before(a.ExpiresAt) {
			c := *a
			out = append(out, &c)
		}
	}
	return out, nil
}
