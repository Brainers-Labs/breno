package platform

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// Workspace membership roles (migrations 075, 087). There is exactly one
// owner per workspace; ownership moves only through TransferOwnership.
const (
	RoleOwner      = "owner"
	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleMember     = "member"
	RoleViewer     = "viewer"
)

var (
	ErrInvalidRole    = errors.New("role must be super_admin, admin, member or viewer")
	ErrOwnerImmutable = errors.New("the workspace owner can't be changed or removed; transfer ownership first")
	ErrOwnerOnly      = errors.New("only the workspace owner can do this")
	ErrRoleRank       = errors.New("you can only manage people in roles below your own")
)

// AssignableRole reports whether role can be given through a role change
// (everything except owner).
func AssignableRole(role string) bool {
	switch role {
	case RoleSuperAdmin, RoleAdmin, RoleMember, RoleViewer:
		return true
	}
	return false
}

// InvitableRole reports whether role can be given through an invitation. A
// super admin is appointed by the owner from an existing membership only.
func InvitableRole(role string) bool {
	switch role {
	case RoleAdmin, RoleMember, RoleViewer:
		return true
	}
	return false
}

// roleRank orders roles by authority.
func roleRank(role string) int {
	switch role {
	case RoleOwner:
		return 4
	case RoleSuperAdmin:
		return 3
	case RoleAdmin:
		return 2
	case RoleMember:
		return 1
	}
	return 0
}

// CheckRoleChange enforces who may change whose role (newRole != "") or
// remove whom (newRole == ""), on top of the users:write permission:
//
//   - the owner can't be changed or removed (transfer ownership instead);
//   - only the owner appoints or removes a super admin;
//   - a super admin manages admins and everyone below;
//   - an admin manages members and viewers only ("team roles below admin").
func (s *UserService) CheckRoleChange(ctx context.Context, orgID, actorID, targetID uuid.UUID, newRole string) error {
	if newRole != "" && !AssignableRole(newRole) {
		return ErrInvalidRole
	}
	target, err := s.memberRole(ctx, targetID, orgID)
	if err != nil {
		return err
	}
	if target == RoleOwner {
		return ErrOwnerImmutable
	}
	actor, err := s.memberRole(ctx, actorID, orgID)
	if err != nil {
		return err
	}
	if actor == RoleOwner {
		return nil
	}
	if target == RoleSuperAdmin || newRole == RoleSuperAdmin {
		return ErrOwnerOnly
	}
	if actorID == targetID {
		// Stepping down is fine; raising your own role is not.
		if newRole == "" || roleRank(newRole) <= roleRank(actor) {
			return nil
		}
		return ErrRoleRank
	}
	if roleRank(target) >= roleRank(actor) || roleRank(newRole) >= roleRank(actor) {
		return ErrRoleRank
	}
	return nil
}
