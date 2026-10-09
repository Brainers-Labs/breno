package ratelimit

import (
	"testing"
	"time"
)

// The refill arithmetic is the whole policy, and it is time-dependent, so it is
// driven by an explicit clock rather than by sleeping: a test that waits for a
// real minute to pass is a test nobody runs.
func TestRefill_Arithmetic(t *testing.T) {
	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		state     TokenState
		advance   time.Duration
		rate      float64 // tokens per second
		burst     float64
		cost      float64
		wantToken float64
		wantWait  time.Duration
	}{
		{
			name: "a bucket never seen starts full, so a cold deployment is not throttled",
			rate: 1, burst: 5, cost: 1,
			wantToken: 5, wantWait: 0,
		},
		{
			name:  "an empty bucket with no elapsed time reports the full wait",
			state: TokenState{Tokens: 0, UpdatedAt: base},
			rate:  1, burst: 5, cost: 1,
			wantToken: 0, wantWait: time.Second,
		},
		{
			name:    "elapsed time refills up to the cost",
			state:   TokenState{Tokens: 0, UpdatedAt: base},
			advance: 2 * time.Second,
			rate:    1, burst: 5, cost: 2,
			wantToken: 2, wantWait: 0,
		},
		{
			name:    "a partly refilled bucket reports only the shortfall",
			state:   TokenState{Tokens: 1, UpdatedAt: base},
			advance: 2 * time.Second,
			rate:    1, burst: 5, cost: 3,
			wantToken: 3, wantWait: 0,
		},
		{
			name:    "refill is capped at the burst, never banked",
			state:   TokenState{Tokens: 0, UpdatedAt: base},
			advance: time.Hour,
			rate:    1, burst: 5, cost: 1,
			wantToken: 5, wantWait: 0,
		},
		{
			name:  "a fractional wait rounds up, so the retry does not land a hair short",
			state: TokenState{Tokens: 0, UpdatedAt: base},
			rate:  0.5, burst: 5, cost: 1,
			wantToken: 0, wantWait: 2 * time.Second,
		},
		{
			name:  "a sub-millisecond shortfall still reports a millisecond, never zero",
			state: TokenState{Tokens: 0.9995, UpdatedAt: base},
			rate:  1000, burst: 5, cost: 1,
			wantToken: 0.9995, wantWait: time.Millisecond,
		},
		{
			name:    "a clock that went backwards does not mint tokens",
			state:   TokenState{Tokens: 1, UpdatedAt: base.Add(10 * time.Second)},
			advance: -10 * time.Second,
			rate:    1, burst: 5, cost: 2,
			wantToken: 1, wantWait: time.Second,
		},
		{
			name:    "an unbudgeted provider has no bucket at all",
			state:   TokenState{Tokens: 3, UpdatedAt: base},
			advance: time.Second,
			rate:    0, burst: 5, cost: 1,
			wantToken: 0, wantWait: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := base.Add(tc.advance)
			if tc.advance < 0 {
				now = base // the backwards case: state is 10s ahead of this clock
			}
			got, wait := refill(tc.state, now, tc.rate, tc.burst, tc.cost)
			if wait != tc.wantWait {
				t.Errorf("wait = %v, want %v", wait, tc.wantWait)
			}
			if tc.rate <= 0 {
				if got != (TokenState{}) {
					t.Errorf("unbudgeted state = %+v, want the zero value", got)
				}
				return
			}
			if got.Tokens != tc.wantToken {
				t.Errorf("tokens = %v, want %v", got.Tokens, tc.wantToken)
			}
			if !got.UpdatedAt.Equal(now) {
				t.Errorf("updatedAt = %v, want %v (the clock must be re-anchored)", got.UpdatedAt, now)
			}
		})
	}
}

// A re-anchored bucket must resume refilling from the corrected clock, not from
// the timestamp it was holding — otherwise a single backwards step freezes the
// bucket until wall time catches up with the old reading.
func TestRefill_BackwardsClockResumesFromTheCorrection(t *testing.T) {
	base := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	// The state claims to be 10s in the future with an empty bucket.
	state := TokenState{Tokens: 0, UpdatedAt: base.Add(10 * time.Second)}
	state, wait := refill(state, base, 1, 5, 1)
	if wait != time.Second {
		t.Fatalf("wait = %v, want 1s (no tokens may be minted from the gap)", wait)
	}

	// One second later, one token must be available — the 10s the clock skipped
	// forward must not have been charged to the bucket, nor may the bucket wait
	// out the stale future timestamp.
	if _, wait := refill(state, base.Add(time.Second), 1, 5, 1); wait != 0 {
		t.Errorf("wait = %v, want 0; the bucket did not resume from the corrected clock", wait)
	}
}

func TestTTLFor(t *testing.T) {
	tests := []struct {
		name  string
		rate  float64
		burst float64
		want  time.Duration
	}{
		{"empty to full plus a second of slack", 1, 5, 6 * time.Second},
		{"rounded up to the millisecond", 3, 1, 1334 * time.Millisecond},
		{"no bucket, no key to expire", 0, 5, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ttlFor(tc.rate, tc.burst); got != tc.want {
				t.Errorf("ttlFor(%v, %v) = %v, want %v", tc.rate, tc.burst, got, tc.want)
			}
		})
	}
}
