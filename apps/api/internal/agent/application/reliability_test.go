package application

import "testing"

func TestIsTransientErr(t *testing.T) {
	transient := []string{
		"qwen HTTP request failed: Post ...",
		"context deadline exceeded",
		"dial tcp 1.2.3.4:443: i/o timeout",
		"read: connection reset by peer",
		"429 Too Many Requests",
		"provider returned 503 Service Unavailable",
		"network is unreachable",
	}
	for _, m := range transient {
		if !isTransientErr(m) {
			t.Errorf("expected transient: %q", m)
		}
	}

	permanent := []string{
		"qwen non-retryable error 401: Incorrect API key provided",
		"400 Bad Request: invalid model",
		"unknown provider: foo",
		"validation failed: goal is required",
	}
	for _, m := range permanent {
		if isTransientErr(m) {
			t.Errorf("expected permanent (no retry): %q", m)
		}
	}
}
