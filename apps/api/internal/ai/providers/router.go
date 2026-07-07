package providers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// RoutingProvider fronts an ordered list of ModelProviders: it calls the
// primary, and on error falls through to each fallback in turn. This gives
// the platform provider portability (audit AI-6) and resilience to a single
// provider's outage without any change to business logic.
type RoutingProvider struct {
	providers []ModelProvider
	log       *slog.Logger
}

// NewRoutingProvider builds a router. The first provider is the primary; the
// rest are fallbacks tried in order.
func NewRoutingProvider(log *slog.Logger, primary ModelProvider, fallbacks ...ModelProvider) *RoutingProvider {
	if log == nil {
		log = slog.Default()
	}
	all := append([]ModelProvider{primary}, fallbacks...)
	return &RoutingProvider{providers: all, log: log}
}

func (r *RoutingProvider) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	var errs []error
	for i, p := range r.providers {
		resp, err := p.Generate(ctx, req)
		if err == nil {
			return resp, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
		if i < len(r.providers)-1 {
			r.log.Warn("model provider failed, falling back",
				slog.String("failed", p.Name()),
				slog.String("next", r.providers[i+1].Name()),
				slog.Any("error", err))
		}
	}
	return GenerateResponse{}, fmt.Errorf("all model providers failed: %w", errors.Join(errs...))
}

// Health is healthy if at least one provider is reachable.
func (r *RoutingProvider) Health(ctx context.Context) error {
	var errs []error
	for _, p := range r.providers {
		if err := p.Health(ctx); err == nil {
			return nil
		} else {
			errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
		}
	}
	return fmt.Errorf("no healthy model provider: %w", errors.Join(errs...))
}

func (r *RoutingProvider) Name() string {
	if len(r.providers) == 0 {
		return "routing(empty)"
	}
	names := make([]string, len(r.providers))
	for i, p := range r.providers {
		names[i] = p.Name()
	}
	return "routing[" + join(names, ">") + "]"
}

func join(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
