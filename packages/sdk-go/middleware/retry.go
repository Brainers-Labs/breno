package middleware

import (
	"net/http"
	"time"
)

type RetryRoundTripper struct {
	Next       http.RoundTripper
	MaxRetries int
	Backoff    time.Duration
}

func (r *RetryRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var resp *http.Response
	var err error

	for i := 0; i <= r.MaxRetries; i++ {
		if i > 0 {
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(r.Backoff * time.Duration(1<<i)):
			}
		}

		// Recreate request context wrapper
		reqCopy := req.Clone(req.Context())
		resp, err = r.Next.RoundTrip(reqCopy)
		if err == nil && resp.StatusCode < 500 {
			return resp, nil
		}
	}

	return resp, err
}
