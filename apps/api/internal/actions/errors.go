package actions

import "errors"

var (
	ErrToolNotAllowedForWorkspace = errors.New("tool not allowed for workspace type")
	ErrActionNotFound             = errors.New("action not found")
	ErrNotApproved                = errors.New("action not approved for execution")
	ErrNotOwner                   = errors.New("only requesting actor may confirm or execute")
	ErrAlreadyDecided             = errors.New("action already decided")
	ErrUnsupportedLevel           = errors.New("autonomy level 4-5 is PRE-MVP and not supported")
	ErrNotMember                  = errors.New("actor is not a member of workspace")
	ErrMissingWorkspace           = errors.New("workspace_id required")
	ErrMissingActor               = errors.New("actor_id required")
)
