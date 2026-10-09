// Package ratelimit bounds how fast the connector framework calls each
// provider's API (9A).
//
// Every provider publishes a request limit and the connector manifests already
// declare them. Nothing consulted those declarations, so the sync path found
// out about the limit the way every other client does: by being refused. That
// costs a round trip that cannot succeed, burns a retry attempt, and — because
// a rate-limited job is deferred by its Retry-After — leaves the connection's
// schedule depending on how politely the provider said no. Worse, the failure
// arrives after the work is claimed: a worker holds a slot to find out it
// should have waited.
//
// This package answers the question *before* the call. A provider call is
// booked against a token bucket; when the bucket is empty the job is deferred
// (`next_attempt_at`) rather than the worker sleeping on it.
//
// Granularity, stated honestly: one unit is one provider Sync call — one object
// kind in one batch. Most providers fetch a single page per call, so that is
// close to one HTTP request. A provider that fans out inside a single call
// (Slack walks every member channel in one SyncMessages) consumes one unit for
// the whole fan-out. This is a job-admission control that keeps the request
// rate near the provider's limit, not an exact per-request accountant.
//
// Two buckets gate every call, both of which must have a token:
//
//	(provider, org)     the workspace's own allowance. Almost every provider
//	                    meters per workspace, per user or per token rather than
//	                    per app, so this bucket carries the published number
//	                    as-is — one workspace may use the whole of it without
//	                    being slowed down by how many other workspaces exist.
//	(provider, global)  a deployment-wide ceiling above that: the per-workspace
//	                    allowance times a fan-out assumption
//	                    (SYNC_BUDGET_GLOBAL_FANOUT, default 8). It exists for
//	                    the providers that do have an app-level quota — Jira
//	                    and Confluence meter a points pool shared by every
//	                    tenant — and as a backstop for the rest. It is sized to
//	                    bind only when the deployment collectively outruns one
//	                    workspace's rate, never merely because many workspaces
//	                    are configured.
package ratelimit

import (
	"math"
	"time"
)

// Limits is one provider's request budget.
type Limits struct {
	// PerMinute is how many provider calls ONE WORKSPACE may make per minute.
	// It is the provider's published limit, which is per workspace, per user or
	// per token for all but two of the catalog. Zero (or less) disables the
	// budget for this provider — which is what an unregistered provider and a
	// provider whose manifest declares no limit both resolve to.
	PerMinute float64
	// Burst is the bucket's capacity: how many calls may be made back to back
	// before the rate matters. Zero means one second's worth of PerMinute,
	// which allows no bursting — the strict reading of a rate limit.
	Burst float64
}

// Bucket is one token bucket's configuration: a key to hold its state under and
// the rate it refills at.
type Bucket struct {
	Key string
	// RatePerSec is the refill rate in tokens per second.
	RatePerSec float64
	// Burst is the capacity.
	Burst float64
	// Scope names the bucket in metrics and in a refusal ("global", "org").
	Scope string
}

// Result is a Store's answer for one call.
type Result struct {
	// Granted reports whether the call was booked. On refusal nothing was
	// consumed from any bucket.
	Granted bool
	// Scope names the bucket that refused ("global" or "org"); empty when
	// Granted.
	Scope string
	// Wait is how long until the call could be booked. Zero when Granted.
	// It is the wait for the bucket that is worst off, which is the earliest
	// a call can go through — a call needs a token in every bucket.
	Wait time.Duration
}

// refill brings a bucket up to date at `now` and reports how long until `cost`
// tokens are available, WITHOUT charging them — the caller deducts only once it
// knows every bucket in the set can pay. Doing it this way is what lets the
// store's two passes be exactly the same shape here and in the Redis script.
//
// This is split out of the store so the arithmetic can be tested against a fake
// clock without a Redis in the room. The script performs the same steps; a test
// drives both with the same clock and compares them, which is what keeps two
// implementations of one policy from drifting apart.
func refill(b TokenState, now time.Time, rate, burst, cost float64) (TokenState, time.Duration) {
	if rate <= 0 { // unbudgeted: no bucket, no state to keep
		return TokenState{}, 0
	}
	if b.UpdatedAt.IsZero() {
		// First sight of the bucket: start full, so a cold deployment is not
		// throttled for its first minute.
		b.Tokens, b.UpdatedAt = burst, now
	}
	if elapsed := now.Sub(b.UpdatedAt); elapsed > 0 {
		b.Tokens = math.Min(burst, b.Tokens+elapsed.Seconds()*rate)
		b.UpdatedAt = now
	} else if elapsed < 0 {
		// A clock that went backwards (an NTP correction, or a test). Treat the
		// state as still current rather than minting tokens from the gap.
		b.UpdatedAt = now
	}
	if b.Tokens >= cost {
		return b, 0
	}
	seconds := (cost - b.Tokens) / rate
	// Round the wait UP to the millisecond. Truncating would report a wait
	// that lands a fraction short, the next attempt would be refused again,
	// and the retry would converge only through repeated deferrals.
	wait := time.Duration(math.Ceil(seconds*1000)) * time.Millisecond
	if wait <= 0 {
		wait = time.Millisecond
	}
	return b, wait
}

// TokenState is one bucket's persisted state.
type TokenState struct {
	Tokens    float64
	UpdatedAt time.Time
}

// ttlFor is how long a bucket's state is kept after a write: long enough to
// refill from empty to full (plus a second of slack), because that is the
// longest a bucket can stay meaningfully non-full. An idle provider's keys then
// disappear instead of accumulating one key per workspace forever.
func ttlFor(rate, burst float64) time.Duration {
	if rate <= 0 {
		return 0
	}
	return time.Duration(math.Ceil(burst/rate*1000)+1000) * time.Millisecond
}
