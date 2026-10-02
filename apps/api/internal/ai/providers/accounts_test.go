package providers

import (
	"context"
	"errors"
	"testing"
)

type fakeProvider struct {
	name string
	err  error
	n    int
}

func (f *fakeProvider) Generate(context.Context, GenerateRequest) (GenerateResponse, error) {
	f.n++
	if f.err != nil {
		return GenerateResponse{}, f.err
	}
	return GenerateResponse{Content: f.name}, nil
}
func (f *fakeProvider) Health(context.Context) error { return f.err }
func (f *fakeProvider) Name() string                 { return f.name }

func TestAccountRouterUsesAccountsInOrderBeforeCredits(t *testing.T) {
	first := &fakeProvider{name: "first", err: errors.New("rate limited")}
	second := &fakeProvider{name: "second"}
	credits := &fakeProvider{name: "credits"}
	var lastErr error
	r := NewAccountRouter([]Account{
		{Label: "first", Provider: first, OnResult: func(err error) { lastErr = err }},
		{Label: "second", Provider: second},
	}, credits)

	ctx, served := TrackServed(context.Background())
	resp, err := r.Generate(ctx, GenerateRequest{})
	if err != nil || resp.Content != "second" {
		t.Fatalf("want the second account to answer, got %q, %v", resp.Content, err)
	}
	if lastErr == nil {
		t.Fatal("the failing account should be told about its error")
	}
	if credits.n != 0 {
		t.Fatal("credits must not be used while an account works")
	}
	if !served.OwnOnly() {
		t.Fatal("a run served by own accounts must be OwnOnly")
	}
}

func TestAccountRouterFallsBackToCreditsAndBillsThem(t *testing.T) {
	r := NewAccountRouter([]Account{{Label: "only", Provider: &fakeProvider{name: "only", err: errors.New("quota")}}}, &fakeProvider{name: "credits"})
	ctx, served := TrackServed(context.Background())
	resp, err := r.Generate(ctx, GenerateRequest{})
	if err != nil || resp.Content != "credits" {
		t.Fatalf("want credits to answer, got %q, %v", resp.Content, err)
	}
	if served.OwnOnly() {
		t.Fatal("a call served by credits must be billed")
	}
	var nilServed *Served
	if nilServed.OwnOnly() {
		t.Fatal("untracked contexts are never OwnOnly")
	}
}
