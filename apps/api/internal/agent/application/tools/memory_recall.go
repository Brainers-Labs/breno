package tools

import (
	"context"

	"github.com/google/uuid"
)

// MemorySectioner is the Ask pipeline's memory recall (search.ContextOrchestrator).
type MemorySectioner interface {
	MemorySection(ctx context.Context, orgID string, question string) (string, int)
}

// MemoryRecall grounds agents in what the workspace remembers — decisions,
// promises, facts people captured. Visibility follows the viewer on ctx: the
// orchestrator runs each task as the person who launched it, so an agent sees
// exactly that person's private memory plus shared workspace memory.
type MemoryRecall struct{ src MemorySectioner }

func NewMemoryRecall(src MemorySectioner) *MemoryRecall { return &MemoryRecall{src: src} }

func (m *MemoryRecall) Name() string { return "memory_recall" }

func (m *MemoryRecall) Gather(ctx context.Context, orgID uuid.UUID, query string, _ int) (string, error) {
	if m.src == nil {
		return "", nil
	}
	text, n := m.src.MemorySection(ctx, orgID.String(), query)
	if n == 0 {
		return "", nil
	}
	return text, nil
}
