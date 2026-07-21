// Package websearch defines the provider abstraction for live public-web
// retrieval, mirroring the ai/providers.ModelProvider pattern: a narrow
// interface here, concrete API clients (e.g. tavily) in subpackages.
package websearch

import "context"

// Result is one web search hit.
type Result struct {
	Title   string
	URL     string
	Snippet string
}

// Provider performs a live web search against a third-party search API.
type Provider interface {
	Name() string
	Search(ctx context.Context, query string) ([]Result, error)
}
