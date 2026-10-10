package domain

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrCredentialExpired is returned by a provider's Sync*/Validate methods
// when the live API rejects the current credential specifically because it
// expired (an HTTP 401, or the provider's equivalent) — as opposed to any
// other failure (network error, rate limit, malformed request). The sync
// engine treats this sentinel specially: refresh the credential via
// RefreshCredentials and retry once, rather than burning the normal
// exponential-backoff retry budget on a request that cannot succeed until
// the token is refreshed.
var ErrCredentialExpired = errors.New("connector: credential expired")

// ErrNotImplemented marks a sync (or auth) path a provider does not
// implement. The sync engine never retries it: nothing about the request
// changes between attempts (catalog-honesty rule, M3).
var ErrNotImplemented = errors.New("connector: not implemented")

// HTTPError is a provider API call that returned a non-2xx status. Providers
// return it (via errors.As) instead of a bare string so the sync engine can
// tell a permanent failure (a 404, a revoked grant) from one worth retrying
// (a 5xx, a 429) and honour the provider's Retry-After.
type HTTPError struct {
	// Op names the call ("github: /repos/x/y").
	Op     string
	Status int
	// RetryAfter is the provider's Retry-After (0 when absent).
	RetryAfter time.Duration
	// Body is a short excerpt of the response.
	Body string
}

func (e *HTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s returned %d: %s", e.Op, e.Status, e.Body)
	}
	return fmt.Sprintf("%s returned %d", e.Op, e.Status)
}

// NewHTTPError builds an HTTPError from a response; body is truncated.
func NewHTTPError(op string, resp *http.Response, body []byte) *HTTPError {
	e := &HTTPError{Op: op, Status: resp.StatusCode, RetryAfter: ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())}
	b := strings.TrimSpace(string(body))
	if len(b) > 200 {
		b = b[:200]
	}
	e.Body = b
	return e
}

// ParseRetryAfter reads a Retry-After header: delay-seconds or an HTTP date.
// 0 when absent or unparseable.
func ParseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs < 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

// RateLimitedError is a provider's rate limit without an HTTP status at
// hand (e.g. GitHub's 403 with X-RateLimit-Remaining: 0).
type RateLimitedError struct {
	Op         string
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("%s: rate limited (retry after %s)", e.Op, e.RetryAfter)
}

// ErrorClass is how the sync engine treats a failure.
type ErrorClass string

const (
	// ErrTransient: worth retrying with backoff (network, 5xx, 408, timeouts).
	ErrTransient ErrorClass = "transient"
	// ErrRateLimited: retry no sooner than the provider asked (429, 503 with
	// Retry-After).
	ErrRateLimited ErrorClass = "rate_limited"
	// ErrPermanent: retrying can't help (other 4xx, not implemented, bad
	// configuration).
	ErrPermanent ErrorClass = "permanent"
	// ErrAuth: the grant was revoked or expired for good — the connection
	// needs someone to sign in again.
	ErrAuth ErrorClass = "auth"
)

// Classify sorts a sync failure and returns the delay the provider asked
// for (Retry-After), if any.
func Classify(err error) (ErrorClass, time.Duration) {
	if err == nil {
		return "", 0
	}
	var rl *RateLimitedError
	if errors.As(err, &rl) {
		return ErrRateLimited, rl.RetryAfter
	}
	var he *HTTPError
	if errors.As(err, &he) {
		switch {
		case he.Status == http.StatusTooManyRequests:
			return ErrRateLimited, he.RetryAfter
		case he.Status == http.StatusServiceUnavailable && he.RetryAfter > 0:
			return ErrRateLimited, he.RetryAfter
		case he.Status == http.StatusUnauthorized:
			return ErrAuth, 0
		case he.Status == http.StatusRequestTimeout:
			return ErrTransient, he.RetryAfter
		case he.Status >= 400 && he.Status < 500:
			return ErrPermanent, 0
		default:
			return ErrTransient, he.RetryAfter
		}
	}
	switch {
	case errors.Is(err, ErrNotImplemented):
		return ErrPermanent, 0
	case errors.Is(err, ErrCredentialExpired), errors.Is(err, ErrAuthRevoked):
		return ErrAuth, 0
	case errors.Is(err, ErrPermanentFailure):
		return ErrPermanent, 0
	}
	return ErrTransient, 0
}

// ErrAuthRevoked: the provider refused the connection's credentials and a
// refresh did not help — someone has to reconnect.
var ErrAuthRevoked = errors.New("connector: access was revoked or expired — reconnect the source")

// ErrPermanentFailure marks a failure no retry can fix (wrap it).
var ErrPermanentFailure = errors.New("connector: permanent failure")
