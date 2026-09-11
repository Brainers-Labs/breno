package attention

import "errors"

var (
	ErrMissingWorkspace      = errors.New("captured event missing workspace_id")
	ErrMissingActor          = errors.New("captured event missing actor_id")
	ErrEmptyContent          = errors.New("captured event empty content")
	ErrWorkspaceBoundary     = errors.New("workspace boundary violation")
	ErrNotMember             = errors.New("actor is not a member of workspace")
	ErrUnsupportedLevel      = errors.New("autonomy level 4-5 is PRE-MVP and not supported")
)
