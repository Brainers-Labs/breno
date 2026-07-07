package sdk

import (
	"context"
)

type ConnectorPlugin interface {
	Sync(ctx context.Context, config map[string]interface{}) (interface{}, error)
}

type ToolPlugin interface {
	Execute(ctx context.Context, arguments map[string]interface{}) (interface{}, error)
}

type PromptPlugin interface {
	Generate(ctx context.Context, arguments map[string]string) (string, error)
}

type WorkflowPlugin interface {
	Run(ctx context.Context, input map[string]interface{}) (interface{}, error)
}
