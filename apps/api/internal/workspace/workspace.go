package workspace

import (
	"time"

	"github.com/google/uuid"
)

// Workspace is the domain alias over the organizations table. There is one
// kind of workspace (Master Documentation ADR-009): it starts with one member
// and grows into a team and an organization. What a workspace may do depends
// on its plan and on each member's role — never on an edition.
type Workspace struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Plan      string     `json:"plan"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// Membership is the domain alias over organization_members. No new table.
type Membership struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	UserID      uuid.UUID  `json:"user_id"`
	Role        string     `json:"role"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// Summary is the workspace-aware view for the switcher.
type Summary struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Plan        string    `json:"plan"`
	MemberCount int       `json:"member_count"`
	Role        string    `json:"role"`
	IsActive    bool      `json:"is_active"`
}
