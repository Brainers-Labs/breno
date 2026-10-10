package providers

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Served records who paid for the model calls made under a context: the
// workspace's own AI accounts ("Your AI accounts", billed by the provider)
// or Breno's models (billed in workspace credits). Billing reads it to skip
// the credit charge for runs served entirely by the workspace's own keys.
type Served struct {
	mu      sync.Mutex
	own     int
	credits int
	labels  []string
}

type servedKey struct{}

// TrackServed returns a context whose model calls are recorded in Served.
func TrackServed(ctx context.Context) (context.Context, *Served) {
	s := &Served{}
	return context.WithValue(ctx, servedKey{}, s), s
}

func servedFrom(ctx context.Context) *Served {
	s, _ := ctx.Value(servedKey{}).(*Served)
	return s
}

func (s *Served) markOwn(label string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.own++
	s.labels = append(s.labels, label)
	s.mu.Unlock()
}

func (s *Served) markCredits() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.credits++
	s.mu.Unlock()
}

// OwnOnly reports whether at least one call was made and every call was
// served by the workspace's own accounts.
func (s *Served) OwnOnly() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.own > 0 && s.credits == 0
}

// Accounts lists the own-account labels that served calls.
func (s *Served) Accounts() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.labels...)
}

// Account is one of the workspace's own model accounts.
type Account struct {
	Label    string
	Provider ModelProvider
	// OnResult (optional) is told how each call went, to show "last used"
	// and the last error in settings.
	OnResult func(err error)
}

// AccountRouter tries the workspace's own accounts in order; when one fails
// (rate limit, quota, outage, bad key) the next is tried, and only when
// every account failed do calls fall back to Breno's models — billed in
// credits.
type AccountRouter struct {
	accounts []Account
	credits  ModelProvider
}

// NewAccountRouter fronts credits with accounts.
func NewAccountRouter(accounts []Account, credits ModelProvider) *AccountRouter {
	return &AccountRouter{accounts: accounts, credits: credits}
}

func (r *AccountRouter) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	var errs []error
	for _, a := range r.accounts {
		resp, err := a.Provider.Generate(ctx, req)
		if a.OnResult != nil {
			a.OnResult(err)
		}
		if err == nil {
			servedFrom(ctx).markOwn(a.Label)
			return resp, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", a.Label, err))
		if ctx.Err() != nil {
			return GenerateResponse{}, errors.Join(errs...)
		}
	}
	if r.credits == nil {
		return GenerateResponse{}, fmt.Errorf("every AI account failed: %w", errors.Join(errs...))
	}
	resp, err := r.credits.Generate(ctx, req)
	if err == nil {
		servedFrom(ctx).markCredits()
	}
	return resp, err
}

func (r *AccountRouter) Health(ctx context.Context) error {
	for _, a := range r.accounts {
		if a.Provider.Health(ctx) == nil {
			return nil
		}
	}
	if r.credits != nil {
		return r.credits.Health(ctx)
	}
	return errors.New("no healthy AI account")
}

func (r *AccountRouter) Name() string {
	n := "accounts["
	for i, a := range r.accounts {
		if i > 0 {
			n += ">"
		}
		n += a.Label
	}
	n += "]"
	if r.credits != nil {
		n += ">" + r.credits.Name()
	}
	return n
}
