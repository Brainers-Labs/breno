package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Store holds the buckets. Take must be atomic: bookings are made from every
// API replica at once, and a read-modify-write that interleaves would let two
// replicas each spend the same token.
//
// Either every bucket in the set is charged, or none is. A call needs a token
// from all of them, so charging the ones that had room and refusing on the
// one that did not would leak budget every time a workspace hit its own cap.
type Store interface {
	Take(ctx context.Context, buckets []Bucket, cost float64, at time.Time) (Result, error)
}

// GlobalBucketKey is the key for a provider's deployment-wide allowance.
func GlobalBucketKey(provider string) string { return "cb:rl:budget:global:" + provider }

// OrgBucketKey is the key for one workspace's share of a provider's allowance.
func OrgBucketKey(provider, orgID string) string {
	return "cb:rl:budget:org:" + provider + ":" + orgID
}

// memoryStore is the reference implementation: the same arithmetic the Redis
// script performs, in Go, against one process's memory.
//
// It is what the unit tests drive with a fake clock, and what the Redis store
// is checked against — two implementations of one policy, which is a thing to
// be suspicious of, so the test that compares them is not optional. It is not
// wired into the API: an in-process bucket would give every replica its own
// full budget, which is exactly the limit this package exists to enforce.
type memoryStore struct {
	mu      sync.Mutex
	buckets map[string]TokenState
}

func newMemoryStore() *memoryStore {
	return &memoryStore{buckets: map[string]TokenState{}}
}

func (m *memoryStore) Take(_ context.Context, buckets []Bucket, cost float64, at time.Time) (Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Two passes, like the script: work out the outcome for every bucket
	// first, then commit. Charging as we go would spend the tokens of the
	// buckets that had room before discovering one that did not.
	next := make([]TokenState, len(buckets))
	result := Result{Granted: true, Wait: 0}
	for i, b := range buckets {
		state, wait := refill(m.buckets[b.Key], at, b.RatePerSec, b.Burst, cost)
		next[i] = state
		if wait > 0 {
			result.Granted = false
			if wait > result.Wait {
				result.Wait, result.Scope = wait, b.Scope
			}
		}
	}
	for i, b := range buckets {
		if b.RatePerSec <= 0 {
			continue
		}
		state := next[i]
		if result.Granted {
			state.Tokens -= cost
		}
		// On a refusal the refill is still kept: a bucket that is never
		// granted would otherwise never accumulate, and would refuse forever.
		m.buckets[b.Key] = state
	}
	return result, nil
}

// RedisStore holds the buckets in Redis so that every API replica shares one
// budget. The arithmetic runs server-side in a script, which is what makes a
// booking atomic without a transaction or a lock.
type RedisStore struct {
	client goredis.UniversalClient
}

// NewRedisStore wraps a Redis client. A nil client is refused rather than
// deferred to the first call: a budget that silently does nothing is worse than
// no budget, because the cluster looks protected and is not.
func NewRedisStore(client goredis.UniversalClient) (*RedisStore, error) {
	if client == nil {
		return nil, fmt.Errorf("ratelimit: a Redis client is required")
	}
	return &RedisStore{client: client}, nil
}

// takeScript charges cost from every bucket, or from none.
//
// KEYS[i] is bucket i; ARGV is [now_ms, cost, count, then rate, burst and
// expiry per bucket]. Times are milliseconds since the epoch because Redis has
// no float time arithmetic worth relying on and Lua's numbers are doubles — ms
// keeps the refill math in integers that stay exact for any realistic rate.
//
// The expiry is passed in rather than recomputed here so that ttlFor stays its
// only definition: two copies of "how long a bucket's state is kept" would be
// one to drift.
const takeScript = `
local now = tonumber(ARGV[1])
local cost = tonumber(ARGV[2])
local n = tonumber(ARGV[3])

local granted = 1
local scope = 0
local wait_ms = 0
local state = {}

for i = 1, n do
  local rate = tonumber(ARGV[3 + (i - 1) * 3 + 1])
  local burst = tonumber(ARGV[3 + (i - 1) * 3 + 2])
  local tokens = burst
  local ts = now
  if rate > 0 then
    local v = redis.call('HMGET', KEYS[i], 't', 'ts')
    if v[1] then
      tokens = tonumber(v[1])
      ts = tonumber(v[2])
    end
    local elapsed = now - ts
    if elapsed < 0 then elapsed = 0 end
    tokens = tokens + elapsed * rate / 1000
    if tokens > burst then tokens = burst end
    -- Re-anchor unconditionally, exactly as refill() in bucket.go does. This is
    -- not cosmetic: leaving ts at the first reading makes every later call
    -- measure elapsed time from it, so the bucket refills as though it had been
    -- idle since then and stops limiting anything.
    ts = now
    if tokens < cost then
      granted = 0
      local w = math.ceil((cost - tokens) / rate * 1000)
      if w <= 0 then w = 1 end
      if w > wait_ms then
        wait_ms = w
        scope = i
      end
    end
  end
  state[i] = { rate, tokens, ts, tonumber(ARGV[3 + (i - 1) * 3 + 3]) }
end

for i = 1, n do
  local rate = state[i][1]
  if rate > 0 then
    local tokens = state[i][2]
    if granted == 1 then tokens = tokens - cost end
    redis.call('HSET', KEYS[i], 't', tokens, 'ts', state[i][3])
    redis.call('PEXPIRE', KEYS[i], state[i][4])
  end
end

return { granted, scope, wait_ms }
`

func (s *RedisStore) Take(ctx context.Context, buckets []Bucket, cost float64, at time.Time) (Result, error) {
	if len(buckets) == 0 {
		return Result{Granted: true}, nil
	}
	keys := make([]string, 0, len(buckets))
	args := make([]interface{}, 0, 3+3*len(buckets))
	args = append(args, at.UnixMilli(), cost, len(buckets))
	for _, b := range buckets {
		keys = append(keys, b.Key)
		args = append(args, b.RatePerSec, b.Burst, ttlFor(b.RatePerSec, b.Burst).Milliseconds())
	}

	raw, err := s.client.Eval(ctx, takeScript, keys, args...).Slice()
	if err != nil {
		return Result{}, fmt.Errorf("ratelimit: %w", err)
	}
	if len(raw) != 3 {
		return Result{}, fmt.Errorf("ratelimit: unexpected script reply (%d values)", len(raw))
	}
	granted, _ := raw[0].(int64)
	scope, _ := raw[1].(int64)
	waitMS, _ := raw[2].(int64)
	if granted == 1 {
		return Result{Granted: true}, nil
	}
	res := Result{Granted: false, Wait: time.Duration(waitMS) * time.Millisecond}
	if scope >= 1 && int(scope) <= len(buckets) {
		res.Scope = buckets[scope-1].Scope
	}
	return res, nil
}
