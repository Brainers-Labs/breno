package domain

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	he := func(status int, ra time.Duration) error {
		return fmt.Errorf("provider: %w", &HTTPError{Op: "x", Status: status, RetryAfter: ra})
	}
	cases := []struct {
		err   error
		class ErrorClass
		after time.Duration
	}{
		{he(404, 0), ErrPermanent, 0},
		{he(400, 0), ErrPermanent, 0},
		{he(403, 0), ErrPermanent, 0},
		{he(401, 0), ErrAuth, 0},
		{he(408, 0), ErrTransient, 0},
		{he(429, 30*time.Second), ErrRateLimited, 30 * time.Second},
		{he(429, 0), ErrRateLimited, 0},
		{he(503, 10*time.Second), ErrRateLimited, 10 * time.Second},
		{he(503, 0), ErrTransient, 0},
		{he(500, 0), ErrTransient, 0},
		{fmt.Errorf("x: %w", ErrNotImplemented), ErrPermanent, 0},
		{fmt.Errorf("x: %w", ErrCredentialExpired), ErrAuth, 0},
		{fmt.Errorf("x: %w", ErrAuthRevoked), ErrAuth, 0},
		{&RateLimitedError{Op: "gh", RetryAfter: time.Minute}, ErrRateLimited, time.Minute},
		{errors.New("connection reset by peer"), ErrTransient, 0},
		{context.DeadlineExceeded, ErrTransient, 0},
	}
	for _, c := range cases {
		class, after := Classify(c.err)
		if class != c.class || after != c.after {
			t.Errorf("Classify(%v) = %s, %s; want %s, %s", c.err, class, after, c.class, c.after)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
	if d := ParseRetryAfter("120", now); d != 2*time.Minute {
		t.Fatalf("seconds: %s", d)
	}
	if d := ParseRetryAfter(now.Add(90*time.Second).Format(http.TimeFormat), now); d != 90*time.Second {
		t.Fatalf("http date: %s", d)
	}
	for _, v := range []string{"", "-5", "soon", now.Add(-time.Hour).Format(http.TimeFormat)} {
		if d := ParseRetryAfter(v, now); d != 0 {
			t.Fatalf("%q: %s", v, d)
		}
	}
	resp := &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"7"}}}
	if e := NewHTTPError("op", resp, []byte("slow down")); e.RetryAfter != 7*time.Second || e.Error() != "op returned 429: slow down" {
		t.Fatalf("NewHTTPError %+v %q", e, e.Error())
	}
}
