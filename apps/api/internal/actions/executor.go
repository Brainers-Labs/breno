package actions

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// ActionExecutor is the provider-side write-back port — layered on top of
// existing ConnectorProvider sync/ingest, not bolted onto it (vision §6.5).
type ActionExecutor interface {
	SupportsAction(action string) bool
	ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error)
}
