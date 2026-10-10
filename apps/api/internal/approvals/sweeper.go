package approvals

import (
	"context"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// OrgLister lists the workspaces to sweep.
type OrgLister func(ctx context.Context) ([]uuid.UUID, error)

// RunSweeper closes lapsed approvals every interval until ctx ends, one
// workspace at a time (each scoped for row-level security), so waiting
// actions and workflow steps are released as expired even if nobody opens
// the inbox.
func (s *Service) RunSweeper(ctx context.Context, orgs OrgLister, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.sweepOnce(ctx, orgs)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) sweepOnce(ctx context.Context, orgs OrgLister) {
	ids, err := orgs(ctx)
	if err != nil {
		s.log.Warn("approval sweeper: list workspaces failed", "error", err)
		return
	}
	for _, id := range ids {
		n, err := s.ExpireDue(postgres.WithOrgID(ctx, id), id)
		if err != nil {
			s.log.Warn("approval sweeper failed", "org_id", id, "error", err)
			continue
		}
		if n > 0 {
			s.log.Info("approvals expired", "org_id", id, "count", n)
		}
	}
}
