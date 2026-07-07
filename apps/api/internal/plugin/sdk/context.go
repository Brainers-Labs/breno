package sdk

import (
	"context"

	"github.com/google/uuid"
)

type PluginContext struct {
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	WorkspaceID    uuid.UUID
	CorrelationID  string
	Permissions    []string
}

type pluginCtxKey struct{}

func WithPluginContext(ctx context.Context, p *PluginContext) context.Context {
	return context.WithValue(ctx, pluginCtxKey{}, p)
}

func FromContext(ctx context.Context) (*PluginContext, bool) {
	p, ok := ctx.Value(pluginCtxKey{}).(*PluginContext)
	return p, ok
}
