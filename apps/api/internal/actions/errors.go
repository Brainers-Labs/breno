package actions

import "errors"

var (
	ErrToolNotAllowedForWorkspace = errors.New("that tool isn't available in this workspace — it isn't registered, or (for an MCP tool) it hasn't been reviewed and enabled")
	ErrActionNotFound             = errors.New("action not found")
	ErrNotApproved                = errors.New("action not approved for execution")
	ErrNotOwner                   = errors.New("only requesting actor may confirm or execute")
	ErrAlreadyDecided             = errors.New("action already decided")
	ErrNotMember                  = errors.New("actor is not a member of workspace")
	ErrMissingWorkspace           = errors.New("workspace_id required")
	ErrMissingActor               = errors.New("actor_id required")
	ErrPolicyDenied               = errors.New("denied by policy")
	ErrApprovalExpired            = errors.New("the approval for this action expired")
	ErrApprovalsUnavailable       = errors.New("approvals are not configured")
)
