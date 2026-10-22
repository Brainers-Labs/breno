package services

import (
	"context"
	"errors"
	"testing"
)

// A link to a private address is the person's input to change: it is reported as
// ErrBlockedURL (a 422 at the API), never as a server fault.
func TestQueueCapture_PrivateAddressesAreBlockedWithAClearError(t *testing.T) {
	svc := youtubeService(t, nil, &spyMeter{capAllowed: true})
	svc.checkURL = nil // the real public-address check, not the test server's allowance
	for _, u := range []string{
		"http://localhost:8080/api/v1/health/live",
		"http://127.0.0.1/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/internal",
		"http://[::1]/",
	} {
		_, _, err := svc.QueueCapture(context.Background(), "org-1", u, "", nil)
		if !errors.Is(err, ErrBlockedURL) {
			t.Errorf("%s: err = %v, want ErrBlockedURL", u, err)
		}
	}
}
