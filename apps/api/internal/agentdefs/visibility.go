package agentdefs

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Visibility values.
const (
	VisibilityWorkspace = "workspace"
	VisibilityPrivate   = "private"
)

// presentation validates a spec's avatar and visibility, keeping the
// current values for anything left empty.
func presentation(spec Spec, curAvatar, curVisibility string) (string, string, error) {
	avatar := strings.TrimSpace(spec.Avatar)
	if avatar == "" {
		avatar = curAvatar
	}
	if utf8.RuneCountInString(avatar) > 16 {
		return "", "", invalid("avatar must be at most 16 characters (an emoji or a short mark)")
	}
	vis := strings.TrimSpace(spec.Visibility)
	if vis == "" {
		vis = curVisibility
	}
	if vis == "" {
		vis = VisibilityWorkspace
	}
	if vis != VisibilityWorkspace && vis != VisibilityPrivate {
		return "", "", invalid("visibility must be workspace or private")
	}
	return avatar, vis, nil
}

// CanSee reports whether a member may see and run an agent: private agents
// are visible to their owner and to workspace managers only.
func (d *Definition) CanSee(userID uuid.UUID, role string) bool {
	if d.Visibility != VisibilityPrivate || canManage(role) {
		return true
	}
	return d.OwnerID != nil && *d.OwnerID == userID
}

// ListVisible lists the agents the caller may see.
func (s *Service) ListVisible(ctx context.Context, orgID, userID uuid.UUID, role string, includeArchived bool) ([]*Definition, error) {
	all, err := s.repo.List(ctx, orgID, includeArchived)
	if err != nil {
		return nil, err
	}
	out := make([]*Definition, 0, len(all))
	for _, d := range all {
		if d.CanSee(userID, role) {
			out = append(out, d)
		}
	}
	return out, nil
}
