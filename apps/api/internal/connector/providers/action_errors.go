package providers

import "errors"

// ErrActionNotConnected: a connector action was asked for but the workspace
// hasn't connected (or configured) that integration, so nothing was sent.
var ErrActionNotConnected = errors.New("isn't connected for this workspace, so nothing was sent")
