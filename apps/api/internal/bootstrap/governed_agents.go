package bootstrap

import (
	"context"
	"fmt"

	agentDefsPkg "company-brain/api/internal/agentdefs"

	"github.com/google/uuid"
)

// governedAgentsAdapter resolves a workspace agent for a workflow step.
type governedAgentsAdapter struct{ svc *agentDefsPkg.Service }

func (a governedAgentsAdapter) Current(ctx context.Context, orgID, id uuid.UUID) (string, int, error) {
	d, err := a.svc.Get(ctx, orgID, id)
	if err != nil {
		return "", 0, err
	}
	if d.Status != agentDefsPkg.StatusActive {
		return "", 0, fmt.Errorf("%s is %s", d.Name, d.Status)
	}
	return d.Runtime, d.CurrentVersion, nil
}
