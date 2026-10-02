package actions

import "context"

type actionCtxKey struct{}

func withAction(ctx context.Context, a *Action) context.Context {
	return context.WithValue(ctx, actionCtxKey{}, a)
}

// FromContext returns the action an executor is running, so a Breno-native
// executor can attribute its result (which agent, which action) — nil
// outside an execution.
func FromContext(ctx context.Context) *Action {
	a, _ := ctx.Value(actionCtxKey{}).(*Action)
	return a
}
