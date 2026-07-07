package graph

import (
	"context"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// orgScope is the single gate every graph explorer read funnels through.
// These tests lock in fail-closed behavior: no authenticated tenant means
// no query runs (audit SEC-4 — the explorer previously served the whole
// graph to any authenticated user).

func TestOrgScope_NoContextDenied(t *testing.T) {
	if _, err := orgScope(context.Background()); err == nil {
		t.Fatal("expected error with no request context, got nil")
	}
}

func TestOrgScope_NoIdentityDenied(t *testing.T) {
	ctx := types.ToContext(context.Background(), &types.RequestContext{})
	if _, err := orgScope(ctx); err == nil {
		t.Fatal("expected error with no identity, got nil")
	}
}

func TestOrgScope_NilOrgDenied(t *testing.T) {
	ctx := types.ToContext(context.Background(), &types.RequestContext{
		Identity: &types.Identity{OrganizationID: uuid.Nil},
	})
	if _, err := orgScope(ctx); err == nil {
		t.Fatal("expected error with nil org, got nil")
	}
}

func TestOrgScope_ValidOrgReturned(t *testing.T) {
	org := uuid.New()
	ctx := types.ToContext(context.Background(), &types.RequestContext{
		Identity: &types.Identity{OrganizationID: org},
	})
	got, err := orgScope(ctx)
	if err != nil {
		t.Fatalf("expected success for valid org, got: %v", err)
	}
	if got != org.String() {
		t.Errorf("expected %s, got %s", org, got)
	}
}
