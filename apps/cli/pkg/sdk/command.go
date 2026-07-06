package sdk

import (
	"company-brain/cli/internal/context"
)

// Command defines the standardized lifecycle of all CLI commands
type Command interface {
	Name() string
	Description() string
	Parse(ctx *context.Context, args []string) error
	Validate(ctx *context.Context) error
	Execute(ctx *context.Context) (interface{}, error)
}
