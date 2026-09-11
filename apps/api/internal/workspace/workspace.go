package workspace

import (
	"time"

	"github.com/google/uuid"
)

// Type is the workspace vocabulary that wraps Organization.AccountType.
// Storage remains organizations.account_type = "personal" | "organization".
// No new enum, no new table — this is an interface-alias-first rename (arch §7.3).
type Type string

const (
	TypePersonal     Type = "personal"
	TypeOrganization Type = "organization"
)

// Workspace is the domain alias over Organization. It exposes the
// Workspace vocabulary (WorkspaceType, Members, IsPersonal) while keeping
// the storage model (organizations table) untouched.
// Every new code path (Context Bridge, tool boundaries, client APIs) should
// use this type; old Organization code remains compatible via Unwrap().
type Workspace struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Type      Type       `json:"type"`
	Plan      string     `json:"plan"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// IsPersonal reports whether this is the user's singleton personal brain.
func (w Workspace) IsPersonal() bool { return w.Type == TypePersonal }

// IsOrganization reports whether this is a shared organizational workspace.
func (w Workspace) IsOrganization() bool { return w.Type == TypeOrganization }

// Scope returns the memory scope derived from workspace type (arch §3).
// Personal memory must never leak to organization and vice versa.
func (w Workspace) Scope() string {
	if w.IsPersonal() {
		return "personal"
	}
	return "organization"
}

// Membership is the domain alias over organization_members. No new table.
type Membership struct {
	ID        uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	UserID    uuid.UUID  `json:"user_id"`
	Role      string     `json:"role"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// Summary is the workspace-aware view for the switcher (arch §8.1).
// Personal is one entry among Organization workspaces, not a separate tree.
type Summary struct {
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Type        Type      `json:"type"`
	Plan        string    `json:"plan"`
	Role        string    `json:"role"`
	IsActive    bool      `json:"is_active"`
}

// fromOrgAccountType converts the stored account_type string to the
// workspace Type, defaulting to personal for empty/unknown (same as
// auth_handler.go:92-94).
func fromOrgAccountType(s string) Type {
	switch s {
	case "organization":
		return TypeOrganization
	case "personal":
		return TypePersonal
	default:
		if s == "" {
			return TypePersonal
		}
		return Type(s)
	}
}
