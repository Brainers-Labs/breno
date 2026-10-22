package services

import (
	"context"
	"sync"
)

// DefaultChunkConcurrency is how many document sections the pipeline sends to
// the embedding and model providers at once. Sections were processed one at a
// time, so a long document took (sections x one model call, 4-13 s each): a
// 10-page file needed about 100 s and a 50-page file about 8 minutes. A small
// pool keeps within typical provider rate limits; AI_CHUNK_CONCURRENCY tunes it.
// DefaultMaxAnalysedSections is how many sections of one document get the full
// analysis (entities, relationships, summary). A very long document is still
// searched in full - every section is embedded - but analysing 10,000 sections
// would take hours of model time for one upload, so the analysed ones are
// spread evenly across the whole text.
const DefaultMaxAnalysedSections = 150

// sampleSections picks at most limit sections, evenly spaced and always
// including the first and the last, in document order. A limit of 0 or less, or
// a document at or under the limit, keeps every section.
func sampleSections[T any](items []T, limit int) []T {
	n := len(items)
	if limit <= 0 || n <= limit {
		return items
	}
	if limit == 1 {
		return items[:1]
	}
	out := make([]T, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, items[i*(n-1)/(limit-1)])
	}
	return out
}

const DefaultChunkConcurrency = 4

// MaxChunkConcurrency bounds the setting so a typo cannot open hundreds of
// connections at once.
const MaxChunkConcurrency = 16

// runBounded calls fn(i) for every i in [0, n) with at most `workers` calls in
// flight, and returns once every call that started has finished. It never
// stops early on a failure: fn records its own outcome by index, so one bad
// item cannot hide the others. Items not yet started when ctx is cancelled are
// skipped, and a panic in fn is contained to that item (it simply never marks
// itself done) instead of taking the process down.
func runBounded(ctx context.Context, n, workers int, fn func(i int)) {
	if n <= 0 {
		return
	}
	if workers < 1 {
		workers = 1
	}
	if workers > n {
		workers = n
	}
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				func() {
					defer func() { _ = recover() }()
					fn(i)
				}()
			}
		}()
	}
loop:
	for i := 0; i < n; i++ {
		select {
		case next <- i:
		case <-ctx.Done():
			break loop
		}
	}
	close(next)
	wg.Wait()
}

// clampConcurrency maps a configured value to a usable pool size.
func clampConcurrency(n int) int {
	switch {
	case n < 1:
		return DefaultChunkConcurrency
	case n > MaxChunkConcurrency:
		return MaxChunkConcurrency
	default:
		return n
	}
}
