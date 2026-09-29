package platform

import "errors"

// Workspace membership roles (migration 075). There is exactly one owner per
// workspace; ownership moves only through TransferOwnership.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleViewer = "viewer"
)

var (
	ErrInvalidRole    = errors.New("role must be admin, member or viewer")
	ErrOwnerImmutable = errors.New("the workspace owner can't be changed or removed; transfer ownership first")
	ErrOwnerOnly      = errors.New("only the workspace owner can do this")
)

// AssignableRole reports whether role can be given through invitations or
// role changes (everything except owner).
func AssignableRole(role string) bool {
	switch role {
	case RoleAdmin, RoleMember, RoleViewer:
		return true
	}
	return false
}
