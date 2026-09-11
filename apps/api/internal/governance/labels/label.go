package labels

import (
	"time"

	"github.com/google/uuid"
)

const (
	SensitivityPublic       = "public"
	SensitivityInternal     = "internal"
	SensitivityConfidential = "confidential"
	SensitivityRestricted   = "restricted"
)

var validSensitivities = map[string]struct{}{
	SensitivityPublic:       {},
	SensitivityInternal:     {},
	SensitivityConfidential: {},
	SensitivityRestricted:   {},
}

func IsValidSensitivity(s string) bool {
	_, ok := validSensitivities[s]
	return ok
}

// DefaultSensitivity is the Phase 1 placeholder reused as single source (Phase 1 envelope §3).
const DefaultSensitivity = SensitivityInternal

// Label is a workspace-scoped entry in knowledge_labels.
type Label struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Name        string     `json:"name"`
	Sensitivity string     `json:"sensitivity"`
	Description string     `json:"description"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Grant binds a label to a role or a user (exactly one).
type Grant struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	LabelID     uuid.UUID  `json:"label_id"`
	RoleID      *uuid.UUID `json:"role_id,omitempty"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	GrantedBy   *uuid.UUID `json:"granted_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (g Grant) IsRoleGrant() bool { return g.RoleID != nil }
func (g Grant) IsUserGrant() bool { return g.UserID != nil }

// rank orders sensitivity tiers for CanRead comparisons (public < internal < confidential < restricted).
func rank(s string) int {
	switch s {
	case SensitivityPublic:
		return 0
	case SensitivityInternal:
		return 1
	case SensitivityConfidential:
		return 2
	case SensitivityRestricted:
		return 3
	default:
		return -1
	}
}

// Normalize returns DefaultSensitivity when empty, else lowercased trimmed value is caller's job.
func Normalize(s string) string {
	if s == "" {
		return DefaultSensitivity
	}
	return s
}
