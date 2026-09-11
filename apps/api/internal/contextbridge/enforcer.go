package contextbridge

import (
	"context"

	"github.com/google/uuid"
)

// AllowedToBridge checks dual membership — helper for callers that need a
// pre-flight check without creating a bridge (arch §5).
func (s *Service) AllowedToBridge(ctx context.Context, actorID, sourceWS, targetWS uuid.UUID) error {
	if sourceWS == targetWS {
		return ErrSameWorkspace
	}
	return s.checkMembership(ctx, actorID, sourceWS, targetWS)
}
